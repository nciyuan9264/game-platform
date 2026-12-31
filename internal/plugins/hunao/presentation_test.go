package hunao

import "testing"

func TestRollEventsKeepAuthoritativeDiceAndRerollIdentity(t *testing.T) {
	r := testRace([]string{"magician", "lackey", "coach"})
	r.Queue = nil
	r.Context = &TurnContext{Player: 0}
	values := []int{6, 2, 3}
	calls := 0
	f := &referee{s: r, die: func() int { value := values[calls]; calls++; return value }}
	for i := range values {
		if i == 1 {
			r.Context.MagicianRerolls = 1
		}
		if i == 2 {
			r.Context = &TurnContext{Player: 0}
		}
		if err := f.step(Task{Type: "roll", P: 0}); err != nil {
			t.Fatal(err)
		}
		event := r.History[len(r.History)-1]
		if len(event.Dice) != 1 || event.Dice[0].Player != 0 || event.Dice[0].Value != values[i] || event.Dice[0].Value != r.Context.Die {
			t.Fatalf("roll %d lost authoritative dice: %+v", i, event)
		}
		if (event.Motion == "reroll") != (i == 1) {
			t.Fatalf("roll %d incorrectly marked reroll: %+v", i, event)
		}
	}
	if calls != 3 || r.History[0].Dice[0].Value != 6 || r.History[1].Dice[0].Value != 2 || r.Racers[1].Pos != 0 {
		t.Fatal("presentation metadata altered rolls, earlier events or game effects")
	}
}
