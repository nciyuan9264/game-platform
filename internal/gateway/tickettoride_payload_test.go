package gateway

import (
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"reflect"
	"testing"
)

func TestTicketToRideTypedPayloads(t *testing.T) {
	for kind, variant := range map[string]string{"game_draw_train": "drawTrain", "game_claim_route": "claimRoute", "game_draw_tickets": "drawTickets", "game_keep_tickets": "keepTickets", "game_pass": "pass"} {
		body := map[string]any{"turnNumber": 7, "phaseVersion": 12}
		got, e := clientCommandPayload(contracts.GameTicketToRide, kind, map[string]any{"tickettoride": map[string]any{variant: body}})
		if e != nil || !reflect.DeepEqual(got, body) {
			t.Fatalf("%s: %v %v", kind, got, e)
		}
		if _, e = clientCommandPayload(contracts.GameTicketToRide, kind, map[string]any{"catan": map[string]any{variant: body}}); e == nil {
			t.Fatal("accepted wrong game union")
		}
	}
}
