package ui

import (
	"testing"

	"github.com/hasdev/forge-ade/app/native/pkg/pet"
)

func TestEmbeddedPetPackLoadsAndDecodes(t *testing.T) {
	pack, err := pet.LoadPackFS(embeddedPetFS, "assets/pets/nsgo-chan", "nsgo-chan")
	if err != nil {
		t.Fatalf("LoadPackFS: %v", err)
	}
	if pack.Name == "" || len(pack.Policy.Rules) == 0 {
		t.Fatalf("expected non-empty pack name and rules")
	}
	for _, r := range pack.Policy.Rules {
		data, err := pack.ReadClip(r.File)
		if err != nil {
			t.Fatalf("ReadClip(%q): %v", r.File, err)
		}
		dec, err := pet.NewFPETDecoder(data)
		if err != nil {
			t.Fatalf("NewFPETDecoder(%q): %v", r.File, err)
		}
		if _, err := dec.Next(); err != nil {
			t.Fatalf("dec.Next(%q): %v", r.File, err)
		}
	}
}
