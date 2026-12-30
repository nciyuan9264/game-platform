package goldminer

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"github.com/nciyuan9264/game-platform/internal/history"
	"math"
	"testing"
	"time"
)

func fixture(n int) *State {
	v, _ := (&Plugin{}).InitRoom(context.Background(), game.RoomConfig{RoomID: "r", OwnerPlayerID: "p0", MaxPlayers: 8, RandomSeed: 123})
	s := v.(*State)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("p%d", i)
		_ = add(s, id, id, "", false, i)
		s.Players[id].Ready = true
	}
	s.Participants = n
	s.At = 100000
	s.StartedAt = time.UnixMilli(s.At)
	startRound(s)
	return s
}
func TestElimination(t *testing.T) {
	s := fixture(3)
	s.Mode = "competitive"
	s.Players["p0"].Money = 800
	s.Players["p1"].Money = 700
	s.Players["p2"].Money = 100
	endRound(s)
	if s.Status != "shop" || !s.Players["p2"].Eliminated {
		t.Fatal("only failed player should exit")
	}
	startRound(s)
	s.Players["p0"].Money = 1500
	endRound(s)
	if s.Status != "end" || len(s.Result.WinnerIDs) != 1 || s.Result.WinnerIDs[0] != "p0" {
		t.Fatal("last player wins")
	}
	s = fixture(2)
	endRound(s)
	if s.Status != "end" || len(s.Result.WinnerIDs) != 0 {
		t.Fatal("team failure")
	}
}
func TestClaimAndDelivery(t *testing.T) {
	s := fixture(2)
	p, q := s.Players["p0"], s.Players["p1"]
	p.Hook = Hook{Phase: "extend", Length: 100}
	x, y := hookPoint(s, p)
	qx, qy := origin(s, q)
	q.Hook = Hook{Phase: "extend", Angle: math.Atan2(x-qx, y-qy), Length: math.Hypot(x-qx, y-qy)}
	s.Minerals = []Mineral{{ID: 1, Kind: "large", X: x, Y: y, Radius: 20, Value: 500, Speed: 1000}}
	tick(s)
	if s.Minerals[0].Owner != "p0" {
		t.Fatal("tie should award once")
	}
	p.Hook.Length = 1
	tick(s)
	tick(s)
	if p.Money != 500 || q.Money != 0 {
		t.Fatal("delivery duplicated")
	}
}
func TestDynamiteAndShop(t *testing.T) {
	s := fixture(1)
	p := s.Players["p0"]
	s.Minerals = []Mineral{{ID: 1, Kind: "large", Owner: "p0", Value: 500, Radius: 31}}
	p.Hook = Hook{Phase: "return", ItemID: 1, Length: 100, Speed: 73}
	p.Dynamite = 1
	_, e := (&Plugin{}).ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: "game_dynamite", PlayerID: "p0", Payload: map[string]any{"round": 1}, SentAt: time.UnixMilli(s.At)})
	if e != nil {
		t.Fatal(e)
	}
	p = s.Players["p0"]
	if p.Money != 0 || p.Dynamite != 0 || !s.Minerals[0].Removed || p.Hook.ItemID != 0 {
		t.Fatal("must abandon own object")
	}
	s.Status = "shop"
	p.Money = 300
	if e = buy(s, p, "strength"); e != nil {
		t.Fatal(e)
	}
	if p.Money != 50 || !p.NextBuffs["strength"] {
		t.Fatal("cash deduction/buff")
	}
	if buy(s, p, "strength") == nil {
		t.Fatal("duplicate buff")
	}
}
func TestDeadlineAndRecovery(t *testing.T) {
	s := fixture(1)
	p := s.Players["p0"]
	p.Money = 700
	p.Hook = Hook{Phase: "return", Length: 500, ItemID: 1, Speed: 1}
	s.Minerals = []Mineral{{ID: 1, Kind: "large", Owner: "p0", Value: 500, Radius: 31}}
	s.At = s.Deadline - 20
	tick(s)
	if s.Rounds[0].Money["p0"] != 700 {
		t.Fatal("unfinished haul scored")
	}
	s = fixture(8)
	for _, p := range s.Players {
		p.AI = true
	}
	at := nextWake(s)
	blob, _ := json.Marshal(s)
	v, e := (&Plugin{}).DecodeState(context.Background(), blob)
	if e != nil {
		t.Fatal(e)
	}
	advance(s, at)
	advance(v.(*State), at)
	a, _ := json.Marshal(s)
	b, _ := json.Marshal(v)
	if string(a) != string(b) {
		t.Fatal("recovery diverged")
	}
}
func TestRejectForgedEvent(t *testing.T) {
	s := fixture(1)
	r, rev := s.Round, s.Revision
	at := nextWake(s)
	_, e := (&Plugin{}).ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: "mining_event", PlayerID: s.OwnerID, ConnectionRef: contracts.ConnectionRef{GatewayNode: "g", SessionID: "s"}, Payload: action{Round: &r, Revision: &rev, At: at}, SentAt: time.UnixMilli(at)})
	if e == nil {
		t.Fatal("forged event")
	}
	r++
	_, e = (&Plugin{}).ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: "game_drop", PlayerID: "p0", Payload: action{Round: &r}, SentAt: time.UnixMilli(s.At)})
	if e == nil {
		t.Fatal("stale round")
	}
}
func TestMapsEightPlayers(t *testing.T) {
	for r := 1; r <= 8; r++ {
		s := fixture(8)
		s.Round = r
		makeMap(s)
		for i, m := range s.Minerals {
			if m.X-m.Radius < 0 || m.X+m.Radius > 960 || m.Y+m.Radius > 600 {
				t.Fatal("outside world", r, i)
			}
			for _, o := range s.Minerals[:i] {
				if math.Hypot(m.X-o.X, m.Y-o.Y) < m.Radius+o.Radius {
					t.Fatal("overlap", r, i)
				}
			}
		}
	}
}
func BenchmarkNextEventEightPlayers(b *testing.B) {
	s := fixture(8)
	for _, p := range s.Players {
		p.AI = true
	}
	for i := 0; i < b.N; i++ {
		nextWake(s)
	}
}

func TestEightAICompleteAllRounds(t *testing.T) {
	s := fixture(8)
	s.Seed = 42
	makeMap(s)
	for _, p := range s.Players {
		p.AI = true
	}
	plugin := &Plugin{}
	for count := 0; count < 10000 && s.Status != "end"; count++ {
		pending, e := plugin.PendingCommands(context.Background(), s)
		if e != nil || len(pending) == 0 {
			t.Fatal("scheduler stopped", e)
		}
		cmd := pending[0]
		_, e = plugin.ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: cmd.Type, PlayerID: cmd.PlayerID, Payload: cmd.Payload, SentAt: cmd.ExecuteAt})
		if e != nil {
			t.Fatal(e)
		}
	}
	if s.Status != "end" || len(s.Rounds) != 8 || s.Result.Reason != "completed" {
		t.Fatal("eight-round simulation did not complete", s.Round, s.Status)
	}
	for _, r := range s.Rounds {
		if r.Target <= 0 {
			t.Fatal("missing round goal")
		}
	}
}

func TestDelayedMiningEventCatchesUpEveryTick(t *testing.T) {
	s := fixture(8)
	for _, p := range s.Players {
		p.AI = true
	}
	plugin := &Plugin{}
	pending, err := plugin.PendingCommands(context.Background(), s)
	if err != nil || len(pending) != 1 {
		t.Fatal("missing scheduled event", err)
	}
	cmd := pending[0]
	at := s.At + 3000
	want := clone(s)
	advance(want, at)
	want.Revision++
	_, err = plugin.ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: cmd.Type, PlayerID: cmd.PlayerID, Payload: cmd.Payload, SentAt: time.UnixMilli(at)})
	if err != nil {
		t.Fatal(err)
	}
	actual, _ := json.Marshal(s)
	expected, _ := json.Marshal(want)
	if string(actual) != string(expected) {
		t.Fatalf("late timer stopped at %d; all 20ms ticks should reach %d", s.At, want.At)
	}
}

func TestDelayedSchedulerCompletesEightRoundsAndReplays(t *testing.T) {
	s := fixture(8)
	s.Seed = 42
	s.Rules.RoundSeconds, s.Rules.ShopSeconds = 10, 5
	s.Rules.Targets = []int{1, 2, 3, 4, 5, 6, 7, 8}
	s.Rules.CooperativeTargets = append([]int{}, s.Rules.Targets...)
	s.Deadline = s.RoundStart + 10000
	makeMap(s)
	for _, p := range s.Players {
		p.AI = true
	}
	plugin := &Plugin{}
	blob, _ := json.Marshal(s)
	replayed, err := plugin.DecodeState(context.Background(), blob)
	if err != nil {
		t.Fatal(err)
	}
	now := s.At
	for count := 0; count < 500 && s.Status != "end"; count++ {
		pending, err := plugin.PendingCommands(context.Background(), s)
		if err != nil || len(pending) != 1 {
			t.Fatal("scheduler stopped", err)
		}
		next := pending[0]
		now = max(now+600, next.ExecuteAt.UnixMilli())
		want := clone(s)
		advance(want, now)
		want.Revision++
		command := contracts.RoomCommand{Type: next.Type, PlayerID: next.PlayerID, Payload: next.Payload, SentAt: time.UnixMilli(now)}
		for _, state := range []game.State{s, replayed} {
			if _, err := plugin.ApplyCommand(context.Background(), state, command); err != nil {
				t.Fatal(err)
			}
			actual, _ := json.Marshal(state)
			expected, _ := json.Marshal(want)
			if string(actual) != string(expected) {
				t.Fatalf("round %d: late event/replay differs from uninterrupted ticks at %d", s.Round, now)
			}
		}
	}
	if s.Status != "end" || len(s.Rounds) != 8 || s.Result.Reason != "completed" {
		t.Fatal("delayed scheduler did not finish eight rounds", s.Round, s.Status)
	}
}

func TestHistoryFramesUseSharedReplayCodec(t *testing.T) {
	s := fixture(2)
	plugin := &Plugin{}
	for _, phase := range []string{"play", "shop", "end"} {
		s.Status = phase
		if phase == "end" {
			s.Result = &Result{Ranks: map[string]int{"p0": 1, "p1": 2}, Money: map[string]int{"p0": 100, "p1": 0}}
		}
		projection, err := plugin.ProjectHistory(context.Background(), s)
		if err != nil || !projection.Started {
			t.Fatalf("%s projection: %v", phase, err)
		}
		encoded, err := history.EncodeReplayFrame(projection.ReplaySchemaVersion, projection.ReplayFrame)
		if err != nil {
			t.Fatalf("%s encoding: %v", phase, err)
		}
		frame, err := history.DecodeReplayFrame(projection.ReplaySchemaVersion, encoded)
		if err != nil {
			t.Fatalf("%s decoding: %v", phase, err)
		}
		var miners map[string]json.RawMessage
		if err := json.Unmarshal(frame.PlayersData, &miners); err != nil || len(miners) != 2 {
			t.Fatalf("%s miner snapshots: %v", phase, err)
		}
	}
}

func TestSharedShopFundsAndPersonalItems(t *testing.T) {
	s := fixture(2)
	s.Status = "shop"
	s.Players["p0"].Money = 0
	s.Players["p1"].Money = 300
	plugin := &Plugin{}
	_, err := plugin.ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: "game_buy", PlayerID: "p0", UserID: "p0", Payload: map[string]any{"round": 1, "item": "strength"}, SentAt: time.UnixMilli(s.At)})
	if err != nil {
		t.Fatal(err)
	}
	if availableCash(s, s.Players["p0"]) != 50 || !s.Players["p0"].NextBuffs["strength"] || s.Players["p1"].NextBuffs["strength"] {
		t.Fatal("team funds or personal inventory incorrect")
	}
	for _, mode := range []string{"competitive", "cooperative"} {
		legacy := fixture(2)
		legacy.Status = "shop"
		legacy.Mode = mode
		legacy.Rules.CooperativeSharedWallet = false
		legacy.Players["p1"].Money = 300
		if err := buy(legacy, legacy.Players["p0"], "strength"); err == nil {
			t.Fatal("personal funds incorrectly shared", mode)
		}
	}
}
func TestSharedShopCannotSpendTheSameFundsTwice(t *testing.T) {
	s := fixture(2)
	s.Status = "shop"
	s.Players["p0"].Money = 100
	s.Players["p1"].Money = 50
	plugin := &Plugin{}
	submit := func(id string) error {
		_, err := plugin.ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: "game_buy", PlayerID: id, UserID: id, Payload: map[string]any{"round": 1, "item": "dynamite"}, SentAt: time.UnixMilli(s.At)})
		return err
	}
	if err := submit("p0"); err != nil {
		t.Fatal(err)
	}
	if err := submit("p1"); err == nil {
		t.Fatal("double spend accepted")
	}
	if availableCash(s, s.Players["p0"]) != 50 || s.Players["p0"].Dynamite != 1 || s.Players["p1"].Dynamite != 0 {
		t.Fatal("rejected purchase mutated team funds")
	}
}
func TestAISometimesMissesAndRemainsDeterministic(t *testing.T) {
	misses, income := 0, 0
	for seed := uint64(1); seed <= 8; seed++ {
		s := fixture(1)
		s.Seed = seed
		s.Players["p0"].AI = true
		makeMap(s)
		other := clone(s)
		deadline := s.Deadline
		advance(s, deadline)
		advance(other, deadline)
		first, _ := json.Marshal(s)
		second, _ := json.Marshal(other)
		if string(first) != string(second) {
			t.Fatal("AI simulation is not deterministic", seed)
		}
		for _, event := range s.Events {
			if event.Kind == "miss" {
				misses++
			}
			if event.Kind == "income" {
				income++
			}
		}
	}
	if misses == 0 || income == 0 {
		t.Fatalf("AI needs both catches and misses: income=%d misses=%d", income, misses)
	}
}

func TestSweptCollisionOrdersContactBeforeSeat(t *testing.T) {
	s := fixture(2)
	s.Minerals = []Mineral{{ID: 1, Kind: "small", X: 480, Y: 200, Radius: 10, Value: 100, Speed: 100}}
	// Aim both miners at the same mineral; higher seat arrives first in this tick.
	for i, id := range s.Order {
		p := s.Players[id]
		x, y := origin(s, p)
		distance := math.Hypot(480-x, 200-y)
		p.Hook = Hook{Phase: "extend", Angle: math.Atan2(480-x, 200-y), Length: distance - 15 - float64(7-i*5), Speed: 420}
	}
	resolveExtensions(s)
	if s.Minerals[0].Owner != "p1" || s.Players["p0"].Hook.ItemID != 0 {
		t.Fatalf("earlier contact did not win: %+v", s.Minerals[0])
	}
	grabs := 0
	for _, e := range s.Events {
		if e.Kind == "grab" {
			grabs++
		}
	}
	if grabs != 1 {
		t.Fatalf("duplicate grab: %d", grabs)
	}
}
func TestSweptContactCatchesBetweenEndpoints(t *testing.T) {
	fraction, ok := contactFraction(0, 0, 100, 0, 50, 0, 5)
	if !ok || math.Abs(fraction-.45) > 1e-9 {
		t.Fatalf("missed swept collision %v %v", fraction, ok)
	}
}

func TestAimedDropLocksValidatedAngle(t *testing.T) {
	for _, delay := range []int64{0, 300, 600} {
		s := fixture(1)
		aimAt := s.At
		angle := swing(s, s.Players["p0"], aimAt)
		_, err := (&Plugin{}).ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: "game_drop", PlayerID: "p0", UserID: "p0", Payload: map[string]any{"round": s.Round, "angle": angle, "aimAt": aimAt}, SentAt: time.UnixMilli(aimAt + delay)})
		if delay > 500 {
			if err == nil {
				t.Fatal("stale aim accepted")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		next := s
		if next.Players["p0"].Hook.Angle != angle {
			t.Fatal("angle changed while packet travelled")
		}
	}
}

func TestEachShopItemOncePerRound(t *testing.T) {
	for _, offer := range Shop {
		t.Run(offer.ID, func(t *testing.T) {
			s := fixture(1)
			s.Status = "shop"
			p := s.Players["p0"]
			p.Money = 10000
			p.Dynamite = 3
			if err := buy(s, p, offer.ID); err != nil {
				t.Fatal(err)
			}
			money, dynamite := p.Money, p.Dynamite
			if err := buy(s, p, offer.ID); err == nil {
				t.Fatal("second purchase in the same shop must fail")
			}
			if p.Money != money || p.Dynamite != dynamite || len(s.Events) != 2 {
				t.Fatal("rejected purchase changed cash, inventory or events")
			}
			startRound(s)
			if p.Buffs["dynamite"] {
				t.Fatal("dynamite purchase must not become a round buff")
			}
			s.Status = "shop"
			if err := buy(s, p, offer.ID); err != nil {
				t.Fatal("next round should allow another purchase", err)
			}
		})
	}
}

func TestMoleAttachesToTipAndStaysClaimed(t *testing.T) {
	for _, kind := range []string{"mole", "diamond-mole"} {
		t.Run(kind, func(t *testing.T) {
			s := fixture(1)
			p := s.Players["p0"]
			p.Hook = Hook{Phase: "extend", Length: 100, Speed: 420}
			x, y := hookPoint(s, p)
			m := mineral(kind)
			m.ID, m.X, m.Y = 1, x+10, y+8
			m.BaseX = m.X - math.Sin(.02*.9+1)*65
			s.Minerals = []Mineral{m}
			tick(s)
			x, y = hookPoint(s, p)
			if p.Hook.ItemID != 1 || s.Minerals[0].Owner != p.PlayerID || math.Hypot(s.Minerals[0].X-x, s.Minerals[0].Y-y) > 1e-9 {
				t.Fatal("grabbed mole must attach to the tip immediately", p.Hook, s.Minerals[0])
			}
			for p.Hook.Phase == "return" {
				tick(s)
				if s.Minerals[0].Owner != p.PlayerID || !s.Minerals[0].Removed && p.Hook.ItemID != 1 {
					t.Fatal("mole escaped during retraction")
				}
			}
			if p.Money != m.Value || !s.Minerals[0].Removed {
				t.Fatal("mole should be delivered once")
			}
		})
	}
}

func TestRopeDoesNotGrabMole(t *testing.T) {
	s := fixture(1)
	p := s.Players["p0"]
	p.Hook = Hook{Phase: "extend", Length: 200, Speed: 420}
	x, y := origin(s, p)
	m := mineral("mole")
	m.ID, m.X, m.Y = 1, x, y+80
	m.BaseX = x - math.Sin(.02*.9+1)*65
	s.Minerals = []Mineral{m}
	tick(s)
	if p.Hook.ItemID != 0 || s.Minerals[0].Owner != "" {
		t.Fatal("only the tip can claim an item, never the rope")
	}
}
func TestReturnReadyAtVisibleDock(t *testing.T) {
	for _, itemID := range []int{0, 1} {
		s := fixture(1)
		p := s.Players["p0"]
		p.Hook = Hook{Phase: "return", Length: idleHookLength + 1, Speed: 100, ItemID: itemID}
		if itemID > 0 {
			s.Minerals = []Mineral{{ID: 1, Kind: "mole", Radius: 15, Value: 2, Owner: p.PlayerID}}
		}
		tick(s)
		if p.Hook.Phase != "swing" || p.Hook.Length != idleHookLength {
			t.Fatal("visible dock must be ready immediately", p.Hook)
		}
		if itemID > 0 && p.Money != 2 {
			t.Fatal("docked item not collected exactly once")
		}
	}
}
