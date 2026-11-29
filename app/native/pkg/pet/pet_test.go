package pet

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func buildTestFPET(w, h, fps, frames int) []byte {
	var payload bytes.Buffer
	fw, _ := flate.NewWriter(&payload, flate.DefaultCompression)
	frameBytes := make([]byte, w*h*4)
	for f := 0; f < frames; f++ {
		for i := 0; i < len(frameBytes); i += 4 {
			frameBytes[i] = byte(f + 1)
			frameBytes[i+3] = 255
		}
		_, _ = fw.Write(frameBytes)
	}
	_ = fw.Close()

	var out bytes.Buffer
	out.WriteString(fpetMagic)
	_ = binary.Write(&out, binary.LittleEndian, uint16(w))
	_ = binary.Write(&out, binary.LittleEndian, uint16(h))
	_ = binary.Write(&out, binary.LittleEndian, uint16(fps))
	_ = binary.Write(&out, binary.LittleEndian, uint16(frames))
	out.Write(payload.Bytes())
	return out.Bytes()
}

func TestFPETDecoder(t *testing.T) {
	data := buildTestFPET(4, 4, 10, 3)
	dec, err := NewFPETDecoder(data)
	if err != nil {
		t.Fatalf("NewFPETDecoder: %v", err)
	}
	if dec.Header().Duration() != 300*time.Millisecond {
		t.Fatalf("unexpected duration: %v", dec.Header().Duration())
	}
	for i := 0; i < 3; i++ {
		fr, err := dec.Next()
		if err != nil {
			t.Fatalf("Next(%d): %v", i, err)
		}
		if fr.Image == nil || fr.Duration != 100*time.Millisecond {
			t.Fatalf("bad frame %d: %+v", i, fr)
		}
	}
	if _, err := dec.Next(); err != io.EOF {
		t.Fatalf("expected io.EOF, got %v", err)
	}
	if err := dec.Rewind(); err != nil {
		t.Fatalf("Rewind: %v", err)
	}
	if _, err := dec.Next(); err != nil {
		t.Fatalf("Next after Rewind: %v", err)
	}
}

func TestPolicyCodingBoost(t *testing.T) {
	raw := `[
		{"Id": "idle", "File": "idle.fpet", "Pool": "Idle", "Weight": 100},
		{"Id": "coding", "File": "coding.fpet", "Pool": "Event", "Weight": 10, "WorkKind": "Coding", "WorkWeight": 1000},
		{"Id": "sleep", "File": "sleep.fpet", "Pool": "Idle", "Weight": 100, "NightOnly": true}
	]`
	pol, err := NewPolicy([]byte(raw))
	if err != nil {
		t.Fatalf("NewPolicy: %v", err)
	}
	day := time.Date(2026, 11, 29, 14, 0, 0, 0, time.Local)
	if w := pol.Weight(pol.Find("sleep"), Context{Now: day}); w != 0 {
		t.Fatalf("expected NightOnly weight 0 at 14:00, got %v", w)
	}
	night := time.Date(2026, 11, 29, 23, 30, 0, 0, time.Local)
	if w := pol.Weight(pol.Find("sleep"), Context{Now: night}); w != 100 {
		t.Fatalf("expected NightOnly weight 100 at 23:30, got %v", w)
	}
	codingRule := pol.Find("coding")
	if w := pol.Weight(codingRule, Context{Now: day, Coding: true}); w != 1010 {
		t.Fatalf("expected coding weight 1010, got %v", w)
	}
	rnd := rand.New(rand.NewPCG(1, 2))
	picked, ok := pol.Pick("Event", Context{Now: day, Coding: true}, rnd)
	if !ok || picked.ID != "coding" {
		t.Fatalf("expected coding rule, got %+v (ok=%v)", picked, ok)
	}
}

func TestActivityTracker(t *testing.T) {
	tr := NewActivityTracker()
	now := time.Now()
	if snap := tr.Snapshot(now); snap.Coding {
		t.Fatalf("expected not coding initially")
	}
	tr.RecordEdit()
	snap := tr.Snapshot(now)
	if !snap.Coding || snap.EditCount != 1 || snap.StatusLabel != "Coding" {
		t.Fatalf("unexpected snapshot after edit: %+v", snap)
	}
	tr.Tick(now.Add(2 * time.Second))
	if snap2 := tr.Snapshot(now.Add(2 * time.Second)); snap2.CodingSeconds < 2 {
		t.Fatalf("expected codingSeconds >= 2, got %d", snap2.CodingSeconds)
	}
}

func TestSpriteSheetAndZipImport(t *testing.T) {
	// Build a 2x2 grid (64x64 cells -> 128x128 PNG) with non-empty pixels in each cell.
	img := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for r := 0; r < 2; r++ {
		for c := 0; c < 2; c++ {
			for y := r*64 + 8; y < (r+1)*64-8; y++ {
				for x := c*64 + 8; x < (c+1)*64-8; x++ {
					img.SetRGBA(x, y, color.RGBA{R: 200, G: 100, B: 150, A: 255})
				}
			}
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}

	tmpDir := t.TempDir()
	zipPath := filepath.Join(tmpDir, "testpet.zip")
	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("os.Create: %v", err)
	}
	zw := zip.NewWriter(zf)
	w1, _ := zw.Create("testpet/pet.json")
	_, _ = w1.Write([]byte(`{"id":"testpet","displayName":"Test Pet","spritesheetPath":"sheet.png"}`))
	w2, _ := zw.Create("testpet/sheet.png")
	_, _ = w2.Write(pngBuf.Bytes())
	_ = zw.Close()
	_ = zf.Close()

	petsDir := filepath.Join(tmpDir, "pets")
	info, err := ImportPetZip(zipPath, petsDir)
	if err != nil {
		t.Fatalf("ImportPetZip: %v", err)
	}
	if info.ID != "testpet" || info.Name != "Test Pet" {
		t.Fatalf("unexpected PetInfo: %+v", info)
	}
	listed := ListInstalledPets(petsDir)
	if len(listed) != 1 || listed[0].ID != "testpet" {
		t.Fatalf("ListInstalledPets: %+v", listed)
	}
	pack, err := LoadPackDir(info.Dir, info.ID)
	if err != nil {
		t.Fatalf("LoadPackDir: %v", err)
	}
	if pack.SpriteSheet == nil || len(pack.SpriteSheet.Rows) != 2 {
		t.Fatalf("expected 2 sprite rows, got %+v", pack.SpriteSheet)
	}
	dec, _, err := pack.OpenClipDecoder("row:0")
	if err != nil {
		t.Fatalf("OpenClipDecoder: %v", err)
	}
	if _, err := dec.Next(); err != nil {
		t.Fatalf("dec.Next: %v", err)
	}
	if err := RemoveInstalledPet(petsDir, "testpet"); err != nil {
		t.Fatalf("RemoveInstalledPet: %v", err)
	}
	if got := ListInstalledPets(petsDir); len(got) != 0 {
		t.Fatalf("expected 0 pets after remove, got %d", len(got))
	}
}

func TestDizzyAndExhaustedStates(t *testing.T) {
	tr := NewActivityTracker()
	now := time.Now()
	// 2 running sessions + 1 subagent -> Dizzy
	tr.SetWorkload(false, false, true, true, 2, 1, 3)
	snap := tr.Snapshot(now)
	if !snap.Dizzy || snap.TotalLoad != 3 {
		t.Fatalf("expected Dizzy with TotalLoad=3, got %+v", snap)
	}
	// 4+ load -> Exhausted as well
	tr.SetWorkload(false, false, true, true, 3, 1, 4)
	snap = tr.Snapshot(now)
	if !snap.Dizzy || !snap.Exhausted {
		t.Fatalf("expected Dizzy and Exhausted at load=4, got %+v", snap)
	}
	// GiveRest clears fatigue and suppresses Exhausted
	tr.GiveRest(10 * time.Minute)
	snap = tr.Snapshot(now)
	if snap.Exhausted || snap.EnergyPct != 100 {
		t.Fatalf("expected GiveRest to restore energy and clear Exhausted, got %+v", snap)
	}
}
