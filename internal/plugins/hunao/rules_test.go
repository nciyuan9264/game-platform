package hunao

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

func testRace(ids []string) *Race {
	r := &Race{Turn: 0, TurnCount: 1, Phase: "setup", Ranked: []int{}, Queue: []Task{}, Deck: []string{}, Bank: make([]int, len(ids)), DuelDeclines: map[int]string{}, History: []Event{}}
	for p, id := range ids {
		r.Racers = append(r.Racers, Racer{Player: p, ID: id, Awards: []int{}})
		r.Queue = append(r.Queue, Task{Type: "setup", P: p, Ability: id})
	}
	for _, a := range Athletes {
		if !slices.Contains(ids, a.ID) {
			r.Deck = append(r.Deck, a.ID)
		}
	}
	r.Queue = append(r.Queue, Task{Type: "barrier"}, Task{Type: "ready"})
	return r
}
func runRace(t *testing.T, r *Race, seed int64) {
	t.Helper()
	rng := rand.New(rand.NewSource(seed))
	f := &referee{s: r, die: func() int { return rng.Intn(6) + 1 }}
	for n := 0; n < 2000 && !r.Done; n++ {
		if r.Pending != nil {
			answer := chooseDecision(r)
			d := r.Pending
			if !slices.ContainsFunc(d.Options, func(o Option) bool { return o.Value == answer }) {
				t.Fatalf("invalid strategy answer %q for %+v", answer, d)
			}
			r.Pending = nil
			task := d.Resume
			task.Answer = answer
			f.trace = nil
			f.add(task)
		} else if r.Phase == "ready" {
			r.Queue = append(r.Queue, Task{Type: "copies"}, Task{Type: "turn-start"})
		}
		if e := f.run(); e != nil {
			t.Fatal(e)
		}
		if n%17 == 0 {
			restored := clone(*r)
			*r = restored
		}
	}
	if !r.Done {
		t.Fatalf("race did not finish: %+v", r.Racers)
	}
	if len(r.Ranked) > 2 {
		t.Fatal("extra awards")
	}
	for _, x := range r.Racers {
		if x.Pos < 0 || x.Pos > 30 {
			t.Fatal("position out of bounds")
		}
	}
}
func TestAll36AthletesFinishWithSnapshotRecovery(t *testing.T) {
	for i, a := range Athletes {
		t.Run(a.ID, func(t *testing.T) {
			ids := []string{a.ID}
			for _, id := range []string{"banana", "legs", "gunk", "coach", "romantic"} {
				if !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
				if len(ids) == 4 {
					break
				}
			}
			for n := 0; n < 3; n++ {
				r := testRace(ids)
				r.Wild = n%2 == 1
				runRace(t, r, int64(i*17+n+1))
			}
		})
	}
}
func TestSimultaneousStopsAndWarpDoNotPass(t *testing.T) {
	r := testRace([]string{"romantic", "banana", "coach", "baba_yaga"})
	r.Queue = nil
	r.Racers[0].Pos = 12
	r.Racers[1].Pos = 8
	r.Racers[2].Pos = 7
	r.Racers[3].Pos = 5
	f := &referee{s: r, die: func() int { return 3 }}
	f.add(Task{Type: "move", Specs: []Spec{{P: 1, N: 2}, {P: 2, N: 3}}})
	if e := f.run(); e != nil {
		t.Fatal(e)
	}
	if r.Racers[0].Pos != 12 {
		t.Fatal("simultaneous arrivals triggered Romantic")
	}
	f.add(Task{Type: "warp", Targets: []Target{{P: 2, To: 11}}})
	if e := f.run(); e != nil {
		t.Fatal(e)
	}
	if r.Racers[2].Tripped {
		t.Fatal("warp incorrectly passed Banana")
	}
}
func TestRocketAndTripSkipWithoutRolling(t *testing.T) {
	r := testRace([]string{"rocket_scientist", "coach", "banana"})
	r.Queue = nil
	r.Phase = "turn"
	r.Context = &TurnContext{Player: 0, Die: 4, Amount: 4}
	calls := 0
	f := &referee{s: r, die: func() int { calls++; return 6 }}
	f.add(Task{Type: "modify-choice", P: 0, Answer: "double"}, Task{Type: "main-move", P: 0}, Task{Type: "after-main", P: 0})
	if e := f.run(); e != nil {
		t.Fatal(e)
	}
	if !r.Racers[0].Tripped {
		t.Fatal("rocket did not trip")
	}
	r.Context = &TurnContext{Player: 0}
	f.main(0)
	if r.Pending == nil || r.Pending.Options[0].Value != "recover" {
		t.Fatal("missing recovery")
	}
	r.Pending = nil
	f.add(Task{Type: "main-choice", P: 0, Answer: "recover"})
	if e := f.run(); e != nil {
		t.Fatal(e)
	}
	if calls != 0 || r.Racers[0].Tripped {
		t.Fatal("recovery rolled or left tripped")
	}
}
func TestOnlyFinalRollTriggersLackey(t *testing.T) {
	r := testRace([]string{"magician", "lackey", "coach"})
	r.Queue = nil
	r.Phase = "turn"
	r.Context = &TurnContext{Player: 0, Die: 6, Amount: 6}
	f := &referee{s: r, die: func() int { return 2 }}
	f.add(Task{Type: "reroll-choice", P: 0, Answer: "magician"})
	if e := f.run(); e != nil {
		t.Fatal(e)
	}
	if r.Context.Die != 2 || r.Racers[1].Pos != 0 {
		t.Fatal("discarded 6 triggered Lackey")
	}
	r.Pending = nil
	f.add(Task{Type: "reroll-choice", P: 0, Answer: "keep"})
	if e := f.run(); e != nil {
		t.Fatal(e)
	}
	if r.Racers[1].Pos != 0 {
		t.Fatal("Lackey moved on final 2")
	}
}
func TestMastermindDoubleAwardAndImmediateEnd(t *testing.T) {
	r := testRace([]string{"mastermind", "coach", "banana"})
	r.Queue = nil
	r.Racers[0].Prediction = ptr(0)
	r.Racers[0].Pos = 29
	f := &referee{s: r, die: func() int { return 1 }}
	f.add(movement(0, 1, true), movement(1, 10, false))
	if e := f.run(); e != nil {
		t.Fatal(e)
	}
	if !r.Done || len(r.Racers[0].Awards) != 2 || r.Racers[0].Points != 4 || r.Racers[1].Pos != 0 {
		t.Fatal("incorrect prophet awards or race continued")
	}
}
func TestLongScoocherChainAndBabyOccupancy(t *testing.T) {
	r := testRace([]string{"huge_baby", "scoocher", "coach", "legs"})
	r.Queue = nil
	r.Racers[0].Pos = 10
	r.Racers[1].Pos = 9
	f := &referee{s: r, die: func() int { return 3 }}
	f.add(action(2, "coach", "test ability", movement(1, 1, false)))
	if e := f.run(); e != nil {
		t.Fatal(e)
	}
	if r.Racers[1].Pos == 10 {
		t.Fatal("loop left racer on Huge Baby")
	}
}
func testRoom(t *testing.T, n int, seed uint64) *State {
	t.Helper()
	p := &Plugin{}
	raw, e := p.InitRoom(context.Background(), game.RoomConfig{RoomID: "room", OwnerPlayerID: "p0", RandomSeed: seed, MaxPlayers: n})
	if e != nil {
		t.Fatal(e)
	}
	s := raw.(*State)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("p%d", i)
		if e = connect(s, id, id); e != nil {
			t.Fatal(e)
		}
		s.Roster[id].Ready = true
	}
	return s
}
func TestViewsDoNotLeakLineupsOrFutureRandomness(t *testing.T) {
	s := testRoom(t, 3, 99)
	s.Status = "play"
	s.Phase = "lineup"
	s.GameStartTime = time.Now()
	s.Roster["p0"].Team = []string{"egg"}
	s.Roster["p0"].Lineup = "egg"
	s.Roster["p1"].Team = []string{"banana"}
	p := &Plugin{}
	view, e := p.BuildPlayerView(context.Background(), s, game.ViewRequest{PlayerID: "p1"})
	if e != nil {
		t.Fatal(e)
	}
	bytes, _ := json.Marshal(view)
	for _, term := range []string{"egg", "randomSeed", "randomCounter", "deck", "resume", "queue"} {
		if strings.Contains(string(bytes), term) {
			t.Fatalf("leaked %q: %s", term, bytes)
		}
	}
	safe := aiState(s, "p1")
	if safe.Roster["p0"].Lineup != "" || len(safe.Roster["p0"].Team) != 0 || len(safe.Deck) != 0 || safe.RandomSeed == 99 {
		t.Fatal("AI leaked private information")
	}
	frame, e := p.BuildReplaySnapshot(context.Background(), s, 1, 1, "game_lock_athlete", "p0", map[string]any{"athleteID": "egg"})
	if e != nil {
		t.Fatal(e)
	}
	bytes, _ = json.Marshal(frame)
	if strings.Contains(string(bytes), "egg") {
		t.Fatal("replay leaked secret lineup")
	}
}
func TestRejectedActionsDoNotMutateState(t *testing.T) {
	s := testRoom(t, 3, 17)
	startGame(s, time.Now())
	before, _ := json.Marshal(s)
	p := &Plugin{}
	_, e := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: "p0", Type: "game_draft_athlete", Payload: actionPayload{TurnNumber: ptr(-1), PhaseVersion: ptr(-1), AthleteID: s.Pool[0]}, SentAt: time.Now()})
	after, _ := json.Marshal(s)
	if e == nil || string(before) != string(after) {
		t.Fatal("stale command mutated state")
	}
}

func TestTiedCopyChoiceWaitsUntilActionCompletes(t *testing.T) {
	r := testRace([]string{"copycat", "legs", "coach"})
	r.Queue = nil
	r.Racers[0].CopyTarget = ptr(1)
	r.Racers[0].CopiedPower = "legs"
	r.Racers[0].LeadKey = "1"
	r.Racers[1].Pos = 10
	r.Racers[2].Pos = 10
	f := &referee{s: r}
	f.syncCopies(Task{Type: "copies", InsideMove: true})
	if r.Pending != nil || r.Racers[0].CopiedPower != "legs" {
		t.Fatal("Copy Cat switched during an action")
	}
	f.syncCopies(Task{Type: "copies"})
	if r.Pending == nil || r.Pending.Kind != "copy" {
		t.Fatal("Copy Cat cannot choose after the action")
	}
}

func TestNextMatchKeepsSetupAndClearsTournament(t *testing.T) {
	p := &Plugin{}
	old := testRoom(t, 3, 99)
	old.Mode = "random"
	old.Schedule = "mild"
	old.Roster["p0"].Score = 9
	raw, e := p.InitRoom(context.Background(), game.RoomConfig{RoomID: old.RoomID, OwnerPlayerID: old.OwnerID, MaxPlayers: 3, RandomSeed: 100, RoundNo: 2})
	if e != nil {
		t.Fatal(e)
	}
	if e = p.PrepareNextMatch(context.Background(), old, raw); e != nil {
		t.Fatal(e)
	}
	fresh := raw.(*State)
	if fresh.Mode != "random" || fresh.Schedule != "mild" || fresh.Race != nil || len(fresh.Roster) != 0 {
		t.Fatal("next match did not preserve only room settings")
	}
}
func TestCompleteTournamentsWithThreeToSixPlayers(t *testing.T) {
	ctx := context.Background()
	plugin := &Plugin{}
	for seed := 1; seed <= 24; seed++ {
		s := testRoom(t, 3+seed%4, uint64(seed))
		startGame(s, time.Now())
		rng := rand.New(rand.NewSource(int64(seed)))
		for step := 0; step < 4000 && s.Status != "end"; step++ {
			actors := eligibleActors(s)
			if len(actors) == 0 {
				t.Fatalf("no actor at %s", s.Phase)
			}
			id := actors[0]
			cmd, e := chooseAction(aiState(s, id), id)
			if e != nil {
				t.Fatal(e)
			}
			payload := cmd.Payload.(actionPayload)
			if s.Phase == "draft" {
				payload.AthleteID = s.Pool[rng.Intn(len(s.Pool))]
			}
			if s.Phase == "lineup" {
				options := []string{}
				for _, a := range s.Roster[id].Team {
					if !slices.Contains(s.Roster[id].Used, a) {
						options = append(options, a)
					}
				}
				payload.AthleteID = options[rng.Intn(len(options))]
			}
			cmd.Payload = payload
			cmd.SentAt = time.Now()
			if _, e = plugin.ApplyCommand(ctx, s, cmd); e != nil {
				t.Fatalf("seed %d phase %s action %s: %v", seed, s.Phase, cmd.Type, e)
			}
			if step%41 == 0 {
				data, e := plugin.EncodeState(ctx, s)
				if e != nil {
					t.Fatal(e)
				}
				restored, e := plugin.DecodeState(ctx, data)
				if e != nil {
					t.Fatal(e)
				}
				s = restored.(*State)
			}
		}
		if s.Status != "end" {
			t.Fatalf("seed %d did not finish", seed)
		}
		for _, p := range s.Roster {
			if len(p.RoundScores) != 4 || len(p.Used) != 4 || p.Score < 0 {
				t.Fatal("incomplete tournament")
			}
		}
	}
}
