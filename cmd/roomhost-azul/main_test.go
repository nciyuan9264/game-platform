package main

import (
	"context"
	"testing"

	"github.com/nciyuan9264/game-platform/internal/roomhostapp"
)

func TestCompatibleLiveViewUsesExistingRoomVersion(t *testing.T) {
	for _, version := range []string{"", "azul-v1"} {
		definition, err := liveDefinition(version)
		if err != nil {
			t.Fatal(err)
		}
		want := "azul-v2"
		if version != "" {
			want = version
		}
		if definition.Version != want {
			t.Fatalf("definition version %s, want %s", definition.Version, want)
		}
		if err := roomhostapp.SelfTest(context.Background(), definition); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := liveDefinition("other-engine"); err == nil {
		t.Fatal("accepted unrelated engine version")
	}
}
