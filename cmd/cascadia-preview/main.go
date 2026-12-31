// cascadia-preview is an in-memory localhost harness for real-engine UI checks.
// Production uses roomhost-cascadia and the shared authenticated platform.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"github.com/nciyuan9264/game-platform/internal/plugins/cascadia"
)

const human = "preview-player"

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", serve)
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	fmt.Println("CASCADIA_PREVIEW_WS=ws://127.0.0.1:18204/ws")
	log.Fatal(http.ListenAndServe("127.0.0.1:18204", mux))
}
func serve(w http.ResponseWriter, r *http.Request) {
	u := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool {
		return r.Header.Get("Origin") == "http://127.0.0.1:4173" || r.Header.Get("Origin") == "http://127.0.0.1:4174" || r.Header.Get("Origin") == "http://127.0.0.1:4175"
	}}
	conn, err := u.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	def := cascadia.Definition()
	roomID := r.URL.Query().Get("roomID")
	if roomID == "" {
		roomID = "PREVIEW-CASCADIA"
	}
	matchID := r.URL.Query().Get("matchID")
	if matchID == "" {
		matchID = "preview-cascadia-r1"
	}
	state, err := def.Engine.InitRoom(ctx, game.RoomConfig{RoomID: roomID, OwnerPlayerID: human, MaxPlayers: 4, RandomSeed: 42})
	if err != nil {
		return
	}
	var mu sync.Mutex
	seq := int64(1)
	accepted := map[string]bool{}
	apply := func(actor, kind string, payload any) (game.ApplyResult, error) {
		return def.Engine.ApplyCommand(ctx, state, contracts.RoomCommand{RoomID: roomID, MatchID: matchID, PlayerID: actor, UserID: actor, Type: kind, Payload: payload, SentAt: time.Now().UTC()})
	}
	_, _ = apply(human, "connect", nil)
	for seat := 1; seat < 4; seat++ {
		_, _ = apply(human, "match_add_ai", map[string]any{"seatIndex": seat})
	}
	if r.URL.Query().Get("scene") == "ui-play" {
		_, _ = apply(human, "match_begin", nil)
		_, _ = apply(human, "game_ready", nil)
	}
	send := func() error {
		view, e := def.Engine.BuildPlayerView(ctx, state, game.ViewRequest{PlayerID: human, RoomID: roomID, MatchID: matchID, Seq: seq, PlayerProfiles: map[string]game.PlayerProfile{human: {DisplayName: "预览玩家"}}})
		if e != nil {
			return e
		}
		b, e := json.Marshal(view)
		if e != nil {
			return e
		}
		var data map[string]any
		if e = json.Unmarshal(b, &data); e != nil {
			return e
		}
		if data["type"] == "MATCH_SYNC" {
			data["schemaVersion"] = 2
			data["seq"] = seq
			return conn.WriteJSON(data)
		}
		return conn.WriteJSON(map[string]any{"schemaVersion": 2, "type": "ROOM_SYNC", "roomID": roomID, "matchID": matchID, "seq": seq, "view": map[string]any{"cascadia": data}})
	}
	if send() != nil {
		return
	}
	var queue func([]game.AIRequest)
	queue = func(requests []game.AIRequest) {
		for _, req := range requests {
			req := req
			go func() {
				select {
				case <-ctx.Done():
					return
				case <-time.After(150 * time.Millisecond):
				}
				mu.Lock()
				defer mu.Unlock()
				command, e := def.AI.Decide(ctx, req)
				if e != nil {
					return
				}
				out, e := apply(req.PlayerID, command.Type, command.Payload)
				if e != nil {
					return
				}
				seq++
				if send() != nil {
					cancel()
					return
				}
				queue(out.AIRequests)
			}()
		}
	}
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				mu.Lock()
				pending, e := def.Scheduler.PendingCommands(ctx, state)
				if e == nil {
					for _, command := range pending {
						if time.Now().Before(command.ExecuteAt) {
							continue
						}
						out, e := apply(command.PlayerID, command.Type, command.Payload)
						if e == nil {
							seq++
							if send() != nil {
								cancel()
							}
							queue(out.AIRequests)
						}
					}
				}
				mu.Unlock()
			}
		}
	}()
	for {
		var request struct {
			SchemaVersion int                                   `json:"schemaVersion"`
			CommandID     string                                `json:"commandID"`
			MatchID       string                                `json:"matchID"`
			Type          string                                `json:"type"`
			Payload       map[string]map[string]json.RawMessage `json:"payload"`
		}
		if conn.ReadJSON(&request) != nil {
			return
		}
		mu.Lock()
		acceptedCommand := false
		var out game.ApplyResult
		if request.SchemaVersion == 2 && request.MatchID == matchID && request.CommandID != "" {
			if accepted[request.CommandID] {
				acceptedCommand = true
			} else if payload, e := commandPayload(request.Type, request.Payload); e == nil {
				out, e = apply(human, request.Type, payload)
				if e == nil {
					seq++
					acceptedCommand = true
					accepted[request.CommandID] = true
				}
			}
		}
		message := ""
		if !acceptedCommand {
			message = "本手未完成，请检查选择后重试。"
		}
		e := conn.WriteJSON(map[string]any{"schemaVersion": 2, "type": "COMMAND_RESULT", "roomID": roomID, "matchID": matchID, "seq": seq, "commandID": request.CommandID, "accepted": acceptedCommand, "message": message})
		if e == nil {
			e = send()
		}
		queue(out.AIRequests)
		mu.Unlock()
		if e != nil {
			return
		}
	}
}
func commandPayload(kind string, root map[string]map[string]json.RawMessage) (any, error) {
	group, variant := "cascadia", ""
	switch kind {
	case "game_commit_turn":
		variant = "commitTurn"
	case "game_refresh_wildlife":
		variant = "refreshWildlife"
	case "game_configure":
		variant = "configure"
	case "match_begin", "game_ready":
		group, variant = "common", "empty"
	case "match_ready":
		group, variant = "common", "matchReady"
	case "match_add_ai":
		group, variant = "common", "matchSeat"
	case "match_remove_player":
		group, variant = "common", "removePlayer"
	case "room_update_settings":
		group, variant = "common", "roomSettings"
	default:
		return nil, fmt.Errorf("unsupported command")
	}
	if len(root) != 1 || len(root[group]) != 1 || root[group][variant] == nil {
		return nil, fmt.Errorf("invalid command union")
	}
	var payload map[string]any
	err := json.Unmarshal(root[group][variant], &payload)
	return payload, err
}
