// Local development harness. Production uses roomhost-hunao and platform auth.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/gorilla/websocket"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"github.com/nciyuan9264/game-platform/internal/plugins/hunao"
)

const human = "preview-player"
const roomID = "PREVIEW-HUNAO"
const matchID = "preview-hunao-r1"

func main() {
	addr := os.Getenv("HUNAO_PREVIEW_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18196"
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" {
		log.Fatal("preview must listen on 127.0.0.1")
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", serve)
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	fmt.Printf("HUNAO_PREVIEW_WS=ws://%s/ws\n", listener.Addr())
	log.Fatal(http.Serve(listener, mux))
}
func serve(w http.ResponseWriter, r *http.Request) {
	upgrade := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool {
		host, _, e := net.SplitHostPort(r.Host)
		return e == nil && (host == "127.0.0.1" || host == "localhost")
	}}
	conn, e := upgrade.Upgrade(w, r, nil)
	if e != nil {
		return
	}
	defer conn.Close()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	p := hunao.Definition()
	players := 4
	if r.URL.Query().Get("players") == "6" {
		players = 6
	}
	raw, e := p.Engine.InitRoom(ctx, game.RoomConfig{RoomID: roomID, OwnerPlayerID: human, OwnerUserID: human, MaxPlayers: 6, RandomSeed: 42})
	if e != nil {
		return
	}
	s := raw.(*hunao.State)
	seq := int64(1)
	apply := func(id, kind string, payload any) error {
		_, err := p.Engine.ApplyCommand(ctx, s, contracts.RoomCommand{RoomID: roomID, MatchID: matchID, GameType: hunao.GameType, PlayerID: id, UserID: id, Type: kind, Payload: payload, SentAt: time.Now().UTC()})
		if err == nil {
			seq++
		}
		return err
	}
	if e = apply(human, "connect", nil); e != nil {
		return
	}
	for i := 1; i < players; i++ {
		if e = apply(human, "match_add_ai", map[string]any{"seatIndex": i}); e != nil {
			return
		}
	}
	if r.URL.Query().Get("scene") != "room-ready" && r.URL.Query().Get("scene") != "room-ai" {
		mode := "random"
		if r.URL.Query().Get("mode") == "draft" {
			mode = "draft"
		}
		if e = apply(human, "game_configure", map[string]any{"turnNumber": s.TurnNumber, "phaseVersion": s.PhaseVersion, "mode": mode, "schedule": "alternating"}); e != nil {
			return
		}
		if e = apply(human, "match_begin", nil); e != nil {
			return
		}
		if e = apply(human, "game_ready", nil); e != nil {
			return
		}
	}
	send := func() error {
		view, err := p.Engine.BuildPlayerView(ctx, s, game.ViewRequest{RoomID: roomID, MatchID: matchID, PlayerID: human, Seq: seq, PlayerProfiles: map[string]game.PlayerProfile{human: {UserID: human, DisplayName: "预览玩家"}}})
		if err != nil {
			return err
		}
		body := view.(map[string]any)
		if body["type"] == "MATCH_SYNC" {
			body["schemaVersion"] = 2
			body["seq"] = seq
			return conn.WriteJSON(body)
		}
		delete(body, "type")
		delete(body, "roomID")
		delete(body, "matchID")
		delete(body, "seq")
		return conn.WriteJSON(map[string]any{"schemaVersion": 2, "type": "ROOM_SYNC", "roomID": roomID, "matchID": matchID, "seq": seq, "view": map[string]any{"hunao": body}})
	}
	if send() != nil {
		return
	}
	incoming := make(chan []byte, 8)
	go func() {
		defer cancel()
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			select {
			case incoming <- data:
			case <-ctx.Done():
				return
			}
		}
	}()
	ticker := time.NewTicker(350 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case data := <-incoming:
			var command struct {
				SchemaVersion int                       `json:"schemaVersion"`
				CommandID     string                    `json:"commandID"`
				MatchID       string                    `json:"matchID"`
				Type          string                    `json:"type"`
				Payload       map[string]map[string]any `json:"payload"`
			}
			if json.Unmarshal(data, &command) != nil {
				return
			}
			var payload any
			variant := map[string]string{"game_configure": "configure", "game_draft_athlete": "draftAthlete", "game_lock_athlete": "lockAthlete", "game_race_action": "raceAction", "game_next_race": "nextRace"}[command.Type]
			group := "hunao"
			if variant == "" {
				group = "common"
				variant = map[string]string{"match_ready": "matchReady", "match_add_ai": "matchSeat", "match_remove_player": "removePlayer", "room_update_settings": "roomSettings", "match_begin": "empty", "game_ready": "empty"}[command.Type]
			}
			payload = command.Payload[group][variant]
			if variant == "empty" {
				payload = nil
			}
			err := error(nil)
			if command.SchemaVersion != 2 || command.MatchID != matchID || variant == "" {
				err = fmt.Errorf("invalid command")
			} else {
				err = apply(human, command.Type, payload)
			}
			result := map[string]any{"schemaVersion": 2, "type": "COMMAND_RESULT", "roomID": roomID, "matchID": matchID, "seq": seq, "commandID": command.CommandID, "accepted": err == nil}
			if err != nil {
				result["errorCode"] = "invalid_command"
				result["message"] = err.Error()
			}
			if conn.WriteJSON(result) != nil || send() != nil {
				return
			}
		case <-ticker.C:
			id := ""
			if s.Status == "play" {
				switch s.Phase {
				case "draft":
					id = s.DraftOrder[s.DraftIndex]
				case "lineup":
					for _, candidate := range s.PlayerOrder {
						if s.Roster[candidate].AI && s.Roster[candidate].Lineup == "" {
							id = candidate
							break
						}
					}
				case "race-result":
					for _, candidate := range s.PlayerOrder {
						if s.Roster[candidate].AI && !s.Roster[candidate].NextReady {
							id = candidate
							break
						}
					}
				case "race":
					index := s.Race.Turn
					if s.Race.Pending != nil {
						index = s.Race.Pending.Actor
					}
					id = s.PlayerOrder[index]
				}
			}
			if id != "" && s.Roster[id].AI {
				command, err := p.AI.Decide(ctx, game.AIRequest{PlayerID: id, State: s})
				if err == nil && apply(id, command.Type, command.Payload) == nil {
					if send() != nil {
						return
					}
				}
			}
		}
	}
}
