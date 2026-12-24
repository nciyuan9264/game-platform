// tickettoride-preview is an in-memory, localhost-only development harness. Production
// uses roomhost-tickettoride and the shared platform lifecycle, authentication and log.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"github.com/nciyuan9264/game-platform/internal/plugins/tickettoride"
)

const human = "preview-player"

var variants = map[string]string{"game_draw_train": "drawTrain", "game_claim_route": "claimRoute", "game_draw_tickets": "drawTickets", "game_keep_tickets": "keepTickets", "game_pass": "pass", "match_ready": "matchReady", "match_add_ai": "matchSeat", "match_remove_player": "removePlayer", "room_update_settings": "roomSettings"}

func main() {
	addr := os.Getenv("TICKETTORIDE_PREVIEW_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18194"
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" {
		log.Fatal("preview must bind to 127.0.0.1")
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", serve)
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	fmt.Printf("TICKETTORIDE_PREVIEW_WS=ws://%s/ws\n", listener.Addr())
	log.Fatal(http.Serve(listener, mux))
}
func serve(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	p := tickettoride.Definition()
	state, err := p.Engine.InitRoom(ctx, game.RoomConfig{RoomID: "PREVIEW-TICKETTORIDE", OwnerPlayerID: human, MaxPlayers: 5, RandomSeed: 42})
	if err != nil {
		return
	}
	s := state.(*tickettoride.State)
	var mu sync.Mutex
	seq := int64(1)
	apply := func(id, kind string, payload any) (game.ApplyResult, error) {
		return p.Engine.ApplyCommand(ctx, s, contracts.RoomCommand{RoomID: s.RoomID, MatchID: "preview-tickettoride-r1", PlayerID: id, UserID: id, Type: kind, Payload: payload, SentAt: time.Now().UTC()})
	}
	_, _ = apply(human, "connect", nil)
	for i := 1; i <= 4; i++ {
		_, _ = apply(human, "match_add_ai", map[string]any{"seatIndex": i})
	}
	_, _ = apply(human, "match_begin", nil)
	_, _ = apply(human, "game_ready", nil)
	if r.URL.Query().Get("scene") != "initial" {
		for steps := 0; s.Status == tickettoride.StatusInitial || steps < 50 || s.CurrentPlayer != human || s.Status != tickettoride.StatusTurn || !hasRoute(p, s); steps++ {
			if steps > 1200 {
				return
			}
			cmd, e := p.AI.Decide(ctx, game.AIRequest{PlayerID: s.CurrentPlayer, State: s})
			if e != nil {
				return
			}
			if _, e = apply(cmd.PlayerID, cmd.Type, cmd.Payload); e != nil {
				return
			}
		}
	}
	s.TurnDeadline = time.Now().Add(120 * time.Second)

	send := func() error {
		view, e := p.Engine.BuildPlayerView(ctx, s, game.ViewRequest{PlayerID: human, MatchID: "preview-tickettoride-r1", Seq: seq, PlayerProfiles: map[string]game.PlayerProfile{human: {DisplayName: "预览玩家"}}})
		if e != nil {
			return e
		}
		return conn.WriteJSON(map[string]any{"schemaVersion": 2, "type": "ROOM_SYNC", "roomID": s.RoomID, "matchID": "preview-tickettoride-r1", "seq": seq, "view": map[string]any{"tickettoride": view}})
	}
	if err = send(); err != nil {
		return
	}
	var queue func([]game.AIRequest)
	queue = func(requests []game.AIRequest) {
		for _, request := range requests {
			request := request
			time.AfterFunc(request.Delay, func() {
				select {
				case <-ctx.Done():
					return
				default:
				}
				mu.Lock()
				defer mu.Unlock()
				cmd, e := p.AI.Decide(ctx, request)
				if e != nil {
					return
				}
				out, e := apply(cmd.PlayerID, cmd.Type, cmd.Payload)
				if e == nil {
					seq++
					if send() != nil {
						cancel()
						return
					}
					queue(out.AIRequests)
				}
			})
		}
	}
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				mu.Lock()
				scheduled, _ := p.Scheduler.PendingCommands(ctx, s)
				for _, cmd := range scheduled {
					if !now.Before(cmd.ExecuteAt) {
						out, e := apply(cmd.PlayerID, cmd.Type, cmd.Payload)
						if e == nil {
							seq++
							_ = send()
							queue(out.AIRequests)
						}
					}
				}
				mu.Unlock()
			}
		}
	}()
	for {
		var command struct {
			Type      string                                `json:"type"`
			CommandID string                                `json:"commandID"`
			MatchID   string                                `json:"matchID"`
			Payload   map[string]map[string]json.RawMessage `json:"payload"`
		}
		if err = conn.ReadJSON(&command); err != nil {
			return
		}
		mu.Lock()
		var body any
		group := "tickettoride"
		if len(command.Type) >= 6 && command.Type[:6] == "match_" || command.Type == "room_update_settings" {
			group = "common"
		}
		variant := variants[command.Type]
		if variant != "" {
			if raw := command.Payload[group][variant]; len(raw) > 0 {
				_ = json.Unmarshal(raw, &body)
			}
		}
		out, e := apply(human, command.Type, body)
		if e == nil {
			seq++
		}
		message := ""
		if e != nil {
			message = e.Error()
		}
		_ = conn.WriteJSON(map[string]any{"schemaVersion": 2, "type": "COMMAND_RESULT", "roomID": s.RoomID, "matchID": "preview-tickettoride-r1", "seq": seq, "commandID": command.CommandID, "accepted": e == nil, "message": message})
		if e == nil {
			_ = send()
			queue(out.AIRequests)
		}
		mu.Unlock()
	}
}

func hasRoute(p game.Definition, s *tickettoride.State) bool {
	v, e := p.Engine.BuildPlayerView(context.Background(), s, game.ViewRequest{PlayerID: human})
	if e != nil {
		return false
	}
	return len(v.(map[string]any)["self"].(tickettoride.PrivatePlayer).LegalRoutes) > 0
}
