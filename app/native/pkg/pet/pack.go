package pet

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
)

// BodyRect is the pet's clickable/draggable body region in percentages (0-100).
type BodyRect struct {
	Left   float32 `json:"left"`
	Top    float32 `json:"top"`
	Width  float32 `json:"width"`
	Height float32 `json:"height"`
}

// ClipsMap names the special lifecycle clip IDs in pet.json.
type ClipsMap struct {
	Greeting  string `json:"greeting"`
	Exit      string `json:"exit"`
	Drag      string `json:"drag"`
	Idle      string `json:"idle"`
	Daily     string `json:"daily"`
	DailyHour int    `json:"dailyHour"`
}

// Pack is a loaded pet pack (either clip-based .fpet or sprite-sheet based).
type Pack struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	DisplayName     string   `json:"displayName"`
	Description     string   `json:"description"`
	SpritesheetPath string   `json:"spritesheetPath"`
	Cols            int      `json:"cols"`
	Rows            int      `json:"rows"`
	FPS             int      `json:"fps"`
	Width           float32  `json:"width"`
	Height          float32  `json:"height"`
	Body            BodyRect `json:"body"`
	EventSeconds    float64  `json:"eventSeconds"`
	Clips           ClipsMap `json:"clips"`
	Source          string   `json:"source"`
	License         string   `json:"license"`

	Policy      *Policy
	SpriteSheet *SpriteSheet
	readClip    func(file string) ([]byte, error)
}

// ReadClip loads the raw bytes of a clip file (e.g. "idle.fpet").
func (p *Pack) ReadClip(file string) ([]byte, error) {
	if p == nil || p.readClip == nil {
		return nil, fmt.Errorf("pet: pack has no clip reader")
	}
	return p.readClip(file)
}

// OpenClipDecoder opens a ui.VideoDecoder and returns the clip's playback
// duration for either a sprite-sheet row or an .fpet clip.
func (p *Pack) OpenClipDecoder(file string) (ui.VideoDecoder, time.Duration, error) {
	if p == nil {
		return nil, 0, fmt.Errorf("pet: nil pack")
	}
	if rowIdx, ok := parseSpriteRowRef(file); ok && p.SpriteSheet != nil {
		dec, err := p.SpriteSheet.NewRowDecoder(rowIdx)
		if err != nil {
			return nil, 0, err
		}
		return dec, p.SpriteSheet.RowDuration(rowIdx), nil
	}
	data, err := p.ReadClip(file)
	if err != nil {
		return nil, 0, err
	}
	dec, err := NewFPETDecoder(data)
	if err != nil {
		return nil, 0, err
	}
	return dec, dec.Header().Duration(), nil
}

// LoadPackFS loads a pet pack from an fs.FS (e.g. embedded assets) at root.
func LoadPackFS(fsys fs.FS, root, id string) (*Pack, error) {
	petBytes, err := fs.ReadFile(fsys, path.Join(root, "pet.json"))
	if err != nil {
		return nil, fmt.Errorf("pet %s: read pet.json: %w", id, err)
	}
	var p Pack
	if err := json.Unmarshal(petBytes, &p); err != nil {
		return nil, fmt.Errorf("pet %s: pet.json: %w", id, err)
	}
	if p.SpritesheetPath != "" {
		sheetBytes, err := fs.ReadFile(fsys, path.Join(root, p.SpritesheetPath))
		if err != nil {
			return nil, fmt.Errorf("pet %s: read spritesheet: %w", id, err)
		}
		return finalizeSpriteSheetPack(&p, id, sheetBytes)
	}
	animBytes, err := fs.ReadFile(fsys, path.Join(root, "animations.json"))
	if err != nil {
		return nil, fmt.Errorf("pet %s: read animations.json: %w", id, err)
	}
	pack, err := parseClipPack(id, &p, animBytes)
	if err != nil {
		return nil, err
	}
	pack.readClip = func(file string) ([]byte, error) {
		return fs.ReadFile(fsys, path.Join(root, "clips", file))
	}
	return pack, nil
}

// LoadPackDir loads a pet pack from a filesystem directory.
func LoadPackDir(dir, id string) (*Pack, error) {
	petBytes, err := os.ReadFile(filepath.Join(dir, "pet.json"))
	if err != nil {
		return nil, fmt.Errorf("pet %s: read pet.json: %w", id, err)
	}
	var p Pack
	if err := json.Unmarshal(petBytes, &p); err != nil {
		return nil, fmt.Errorf("pet %s: pet.json: %w", id, err)
	}
	if p.SpritesheetPath != "" {
		sheetPath := filepath.Join(dir, filepath.FromSlash(p.SpritesheetPath))
		sheetBytes, err := os.ReadFile(sheetPath)
		if err != nil {
			return nil, fmt.Errorf("pet %s: read spritesheet: %w", id, err)
		}
		return finalizeSpriteSheetPack(&p, id, sheetBytes)
	}
	animBytes, err := os.ReadFile(filepath.Join(dir, "animations.json"))
	if err != nil {
		return nil, fmt.Errorf("pet %s: read animations.json: %w", id, err)
	}
	pack, err := parseClipPack(id, &p, animBytes)
	if err != nil {
		return nil, err
	}
	pack.readClip = func(file string) ([]byte, error) {
		return os.ReadFile(filepath.Join(dir, "clips", file))
	}
	return pack, nil
}

func finalizeSpriteSheetPack(p *Pack, id string, sheetBytes []byte) (*Pack, error) {
	sheet, err := ParseSpriteSheet(sheetBytes, p.Cols, p.Rows, p.FPS)
	if err != nil {
		return nil, fmt.Errorf("pet %s: %w", id, err)
	}
	p.ID = id
	if p.DisplayName != "" && p.Name == "" {
		p.Name = p.DisplayName
	}
	if p.Name == "" {
		p.Name = id
	}
	p.SpriteSheet = sheet
	p.Policy = buildSpriteSheetPolicy(len(sheet.Rows))
	p.Clips = ClipsMap{
		Greeting: "greeting",
		Idle:     "idle",
		Drag:     "drag",
	}
	if p.Width <= 0 {
		p.Width = float32(sheet.CellW)
	}
	if p.Height <= 0 {
		p.Height = float32(sheet.CellH)
	}
	if p.EventSeconds <= 0 {
		p.EventSeconds = 25
	}
	return p, nil
}

func parseClipPack(id string, p *Pack, animBytes []byte) (*Pack, error) {
	pol, err := NewPolicy(animBytes)
	if err != nil {
		return nil, fmt.Errorf("pet %s: %w", id, err)
	}
	p.ID = id
	if p.DisplayName != "" && p.Name == "" {
		p.Name = p.DisplayName
	}
	if p.Name == "" {
		p.Name = id
	}
	p.Policy = pol
	if p.Width <= 0 {
		p.Width = 120
	}
	if p.Height <= 0 {
		p.Height = 120
	}
	if p.EventSeconds <= 0 {
		p.EventSeconds = 35
	}
	return p, nil
}
