// goldminer-preview is a localhost-only, in-memory harness using the real plugin.
// Production uses roomhost-goldminer and platform authentication/persistence.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/gorilla/websocket"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"github.com/nciyuan9264/game-platform/internal/plugins/goldminer"
	"log"
	"net"
	"net/http"
	"os"
	"sync"
	"time"
)

var ctx = context.Background()
var def = goldminer.Definition()
var variants = map[string]string{"game_configure": "configure", "game_drop": "drop", "game_dynamite": "dynamite", "game_buy": "buy", "game_shop_ready": "shopReady", "match_ready": "matchReady", "match_add_ai": "matchSeat", "match_remove_player": "removePlayer", "room_update_settings": "roomSettings"}

type client struct {
	conn *websocket.Conn
	id   string
}
type runtime struct {
	sync.Mutex
	state   game.State
	seq     int64
	clients map[*client]bool
	timer   *time.Timer
}

func apply(s game.State, id, kind string, payload any, at time.Time) error {
	_, e := def.Engine.ApplyCommand(ctx, s, contracts.RoomCommand{RoomID: "PREVIEW-GOLDMINER", MatchID: "preview-goldminer-r1", UserID: id, PlayerID: id, Type: kind, Payload: payload, SentAt: at})
	return e
}
func initial() game.State {
	s, e := def.Engine.InitRoom(ctx, game.RoomConfig{RoomID: "PREVIEW-GOLDMINER", OwnerPlayerID: "preview-player", MaxPlayers: 8, RandomSeed: 42})
	if e != nil {
		panic(e)
	}
	return s
}
func view(s game.State, id string, seq int64) map[string]any {
	v, e := def.Engine.BuildPlayerView(ctx, s, game.ViewRequest{PlayerID: id, MatchID: "preview-goldminer-r1", Seq: seq, PlayerProfiles: map[string]game.PlayerProfile{id: {DisplayName: "预览矿友"}}})
	if e != nil {
		panic(e)
	}
	m := v.(map[string]any)
	if m["type"] == "MATCH_SYNC" {
		m["schemaVersion"] = 2
		m["seq"] = seq
		return m
	}
	return map[string]any{"schemaVersion": 2, "type": "ROOM_SYNC", "roomID": "PREVIEW-GOLDMINER", "matchID": "preview-goldminer-r1", "seq": seq, "view": map[string]any{"goldminer": m}}
}
func (r *runtime) broadcast() {
	for c := range r.clients {
		_ = c.conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
		if c.conn.WriteJSON(view(r.state, c.id, r.seq)) != nil {
			delete(r.clients, c)
			_ = c.conn.Close()
		}
	}
}
func (r *runtime) schedule() {
	if r.timer != nil {
		r.timer.Stop()
	}
	pending, e := def.Scheduler.PendingCommands(ctx, r.state)
	if e != nil || len(pending) == 0 {
		return
	}
	cmd := pending[0]
	r.timer = time.AfterFunc(max(0, time.Until(cmd.ExecuteAt)), func() {
		r.Lock()
		defer r.Unlock()
		if apply(r.state, cmd.PlayerID, cmd.Type, cmd.Payload, time.Now()) == nil {
			r.seq++
			r.broadcast()
		}
		r.schedule()
	})
}
func fixtures(path string) {
	s := initial()
	now := time.UnixMilli(1800000000000)
	_ = apply(s, "preview-player", "connect", nil, now)
	for i := 1; i < 8; i++ {
		_ = apply(s, "preview-player", "match_add_ai", map[string]any{"seatIndex": i}, now)
	}
	states := []map[string]any{}
	save := func(key string) {
		states = append(states, map[string]any{"key": key, "view": view(s, "preview-player", 2)})
	}
	save("room")
	_ = apply(s, "preview-player", "match_begin", nil, now)
	save("waiting")
	n := s.(*goldminer.State)
	n.Players["preview-player"].AI = true
	n.Players["preview-player"].Name = "预览矿友"
	seen := map[string]bool{}
	for i := 0; i < 10000 && n.Status != "end"; i++ {
		p, e := def.Scheduler.PendingCommands(ctx, s)
		if e != nil || len(p) == 0 {
			break
		}
		c := p[0]
		if e = apply(s, c.PlayerID, c.Type, c.Payload, c.ExecuteAt); e != nil {
			panic(e)
		}
		key := fmt.Sprintf("%s-%d", n.Status, n.Round)
		if !seen[key] {
			save(key)
			seen[key] = true
		}
	}
	save("end")
	blob, _ := json.MarshalIndent(states, "", "  ")
	if e := os.WriteFile(path, blob, 0644); e != nil {
		panic(e)
	}
	fmt.Println("fixtures", len(states))
}
func main() {
	if len(os.Args) == 3 && os.Args[1] == "--single-fixture" {
		writeSingleFixture(os.Args[2])
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "--fixtures" {
		fixtures(os.Args[2])
		return
	}
	addr := os.Getenv("GOLDMINER_PREVIEW_ADDR")
	if addr == "" {
		addr = "127.0.0.1:18196"
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" {
		log.Fatal("preview must bind to localhost")
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	r := &runtime{state: initial(), clients: map[*client]bool{}}
	http.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	http.HandleFunc("/ws", func(w http.ResponseWriter, req *http.Request) {
		u := websocket.Upgrader{CheckOrigin: func(req *http.Request) bool { return req.Host == listener.Addr().String() }}
		conn, e := u.Upgrade(w, req, nil)
		if e != nil {
			return
		}
		defer conn.Close()
		id := req.URL.Query().Get("player")
		if id == "" {
			id = "preview-player"
		}
		c := &client{conn: conn, id: id}
		r.Lock()
		if e = apply(r.state, id, "connect", nil, time.Now()); e != nil {
			r.Unlock()
			return
		}
		r.clients[c] = true
		r.seq++
		r.broadcast()
		r.schedule()
		r.Unlock()
		defer func() {
			r.Lock()
			delete(r.clients, c)
			_ = apply(r.state, id, "disconnect", nil, time.Now())
			r.seq++
			r.broadcast()
			r.schedule()
			r.Unlock()
		}()
		for {
			var cmd struct {
				Type      string                                `json:"type"`
				CommandID string                                `json:"commandID"`
				Payload   map[string]map[string]json.RawMessage `json:"payload"`
			}
			if e = conn.ReadJSON(&cmd); e != nil {
				return
			}
			r.Lock()
			var body any
			group := "goldminer"
			if cmd.Type == "match_ready" || cmd.Type == "match_add_ai" || cmd.Type == "match_remove_player" || cmd.Type == "room_update_settings" {
				group = "common"
			}
			if raw := cmd.Payload[group][variants[cmd.Type]]; len(raw) > 0 {
				_ = json.Unmarshal(raw, &body)
			}
			e = apply(r.state, id, cmd.Type, body, time.Now())
			if e == nil {
				r.seq++
			}
			message := ""
			if e != nil {
				message = e.Error()
			}
			_ = conn.WriteJSON(map[string]any{"schemaVersion": 2, "type": "COMMAND_RESULT", "roomID": "PREVIEW-GOLDMINER", "matchID": "preview-goldminer-r1", "seq": r.seq, "commandID": cmd.CommandID, "accepted": e == nil, "message": message})
			if e == nil {
				r.broadcast()
				r.schedule()
			}
			r.Unlock()
		}
	})
	log.Println("Gold Miner local engine ws://127.0.0.1:18196/ws")
	fmt.Printf("GOLDMINER_PREVIEW_WS=ws://%s/ws\n", listener.Addr())
	log.Fatal(http.Serve(listener, nil))
}
