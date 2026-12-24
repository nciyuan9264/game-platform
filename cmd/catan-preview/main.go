// catan-preview is an in-memory, localhost-only development harness. Production
// uses roomhost-catan and the shared platform lifecycle, authentication and log.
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
	"github.com/nciyuan9264/game-platform/internal/plugins/catan"
)

const human = "preview-player"

var variants = map[string]string{"game_roll_dice": "rollDice", "game_build": "build", "game_buy_development": "buyDevelopment", "game_bank_trade": "bankTrade", "game_offer_trade": "offerTrade", "game_respond_trade": "respondTrade", "game_confirm_trade": "confirmTrade", "game_cancel_trade": "cancelTrade", "game_discard": "discard", "game_move_robber": "moveRobber", "game_steal": "steal", "game_play_development": "playDevelopment", "game_end_turn": "endTurn", "match_ready": "matchReady", "match_add_ai": "matchSeat", "match_remove_player": "removePlayer", "room_update_settings": "roomSettings"}

func main() {
	addr := os.Getenv("CATAN_PREVIEW_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18192"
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
	fmt.Printf("CATAN_PREVIEW_WS=ws://%s/ws\n", listener.Addr())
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
	p := catan.Definition()
	state, err := p.Engine.InitRoom(ctx, game.RoomConfig{RoomID: "PREVIEW-CATAN", OwnerPlayerID: human, MaxPlayers: 4, RandomSeed: 42})
	if err != nil {
		return
	}
	s := state.(*catan.State)
	var mu sync.Mutex
	seq := int64(1)
	apply := func(id, kind string, payload any) (game.ApplyResult, error) {
		return p.Engine.ApplyCommand(ctx, s, contracts.RoomCommand{RoomID: s.RoomID, MatchID: "preview-catan-r1", PlayerID: id, UserID: id, Type: kind, Payload: payload, SentAt: time.Now().UTC()})
	}
	_, _ = apply(human, "connect", nil)
	for i := 1; i <= 2; i++ {
		_, _ = apply(human, "match_add_ai", map[string]any{"seatIndex": i})
	}
	_, _ = apply(human, "match_begin", nil)
	_, _ = apply(human, "game_ready", nil)
	for (s.Status == catan.StatusSettlement || s.Status == catan.StatusRoad) && r.URL.Query().Get("scene") != "opening" {
		cmd, e := p.AI.Decide(ctx, game.AIRequest{PlayerID: s.CurrentPlayer, State: s})
		if e != nil {
			return
		}
		if _, e = apply(cmd.PlayerID, cmd.Type, cmd.Payload); e != nil {
			return
		}
	}
	if r.URL.Query().Get("scene") != "opening" {
		s.CurrentPlayer = human
		s.Status = catan.StatusAction
	}
	if r.URL.Query().Get("scene") == "opening" {
		s.CurrentPlayer = human
		order := []string{human}
		for _, id := range s.PlayerOrder {
			if id != human {
				order = append(order, id)
			}
		}
		s.PlayerOrder = order
		s.SetupOrder = append([]string{}, order...)
		for i := len(s.PlayerOrder) - 1; i >= 0; i-- {
			s.SetupOrder = append(s.SetupOrder, s.PlayerOrder[i])
		}
	} else {
		s.Dice = [2]int{2, 4}
	}
	s.TurnDeadline = time.Now().Add(120 * time.Second)
	for resource, want := range (catan.Resources{4, 3, 2, 3, 5}) {
		if r.URL.Query().Get("scene") == "opening" {
			break
		}
		n := max(0, want-s.Roster[human].Resources[resource])
		s.Bank[resource] -= n
		s.Roster[human].Resources[resource] += n
	}
	send := func() error {
		view, e := p.Engine.BuildPlayerView(ctx, s, game.ViewRequest{PlayerID: human, MatchID: "preview-catan-r1", Seq: seq, PlayerProfiles: map[string]game.PlayerProfile{human: {DisplayName: "预览玩家"}}})
		if e != nil {
			return e
		}
		return conn.WriteJSON(map[string]any{"schemaVersion": 2, "type": "ROOM_SYNC", "roomID": s.RoomID, "matchID": "preview-catan-r1", "seq": seq, "view": map[string]any{"catan": view}})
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
		group := "catan"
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
		_ = conn.WriteJSON(map[string]any{"schemaVersion": 2, "type": "COMMAND_RESULT", "roomID": s.RoomID, "matchID": "preview-catan-r1", "seq": seq, "commandID": command.CommandID, "accepted": e == nil, "message": message})
		if e == nil {
			_ = send()
			queue(out.AIRequests)
		}
		mu.Unlock()
	}
}
