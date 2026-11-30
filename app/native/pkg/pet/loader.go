package pet

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// PetInfo describes an available pet pack (built-in or installed).
type PetInfo struct {
	ID          string
	Name        string
	Description string
	BuiltIn     bool
	Dir         string
}

// PetsDir returns the user directory where custom pet packs are stored
// (~/.forge-ade/pets).
func PetsDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".forge-ade", "pets")
}

// ListInstalledPets scans petsDir for valid pet packs (both nsgo-pet and
// spritesheet-based packs).
func ListInstalledPets(petsDir string) []PetInfo {
	if petsDir == "" {
		return nil
	}
	entries, err := os.ReadDir(petsDir)
	if err != nil {
		return nil
	}
	var out []PetInfo
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		id := ent.Name()
		dir := filepath.Join(petsDir, id)
		raw, err := os.ReadFile(filepath.Join(dir, "pet.json"))
		if err != nil {
			continue
		}
		var meta struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			DisplayName string `json:"displayName"`
			Description string `json:"description"`
		}
		if json.Unmarshal(raw, &meta) != nil {
			continue
		}
		name := meta.DisplayName
		if name == "" {
			name = meta.Name
		}
		if name == "" {
			name = id
		}
		out = append(out, PetInfo{
			ID:          id,
			Name:        name,
			Description: meta.Description,
			Dir:         dir,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// ImportPetZip extracts a .zip pet archive into petsDir/<id>/ and validates
// that it loads as a pet pack. Supports both root-level pet.json and a single
// top-level folder (e.g. nezukocoder/pet.json).
func ImportPetZip(zipPath, petsDir string) (PetInfo, error) {
	if petsDir == "" {
		return PetInfo{}, fmt.Errorf("pets directory not available")
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return PetInfo{}, fmt.Errorf("open zip: %w", err)
	}
	defer zr.Close()

	// Locate pet.json inside the archive to determine prefix & pet ID.
	prefix := ""
	var petJSONBytes []byte
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		clean := filepath.ToSlash(filepath.Clean(f.Name))
		if strings.HasPrefix(clean, "__MACOSX/") {
			continue
		}
		if clean == "pet.json" || strings.HasSuffix(clean, "/pet.json") {
			// Prefer the shallowest pet.json
			if petJSONBytes == nil || strings.Count(clean, "/") < strings.Count(prefix, "/") {
				rc, err := f.Open()
				if err != nil {
					return PetInfo{}, err
				}
				b, err := io.ReadAll(rc)
				_ = rc.Close()
				if err != nil {
					return PetInfo{}, err
				}
				petJSONBytes = b
				if idx := strings.LastIndex(clean, "/"); idx >= 0 {
					prefix = clean[:idx+1]
				} else {
					prefix = ""
				}
			}
		}
	}
	if petJSONBytes == nil {
		return PetInfo{}, fmt.Errorf("archive does not contain pet.json")
	}

	var meta struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		DisplayName string `json:"displayName"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(petJSONBytes, &meta); err != nil {
		return PetInfo{}, fmt.Errorf("invalid pet.json: %w", err)
	}
	id := sanitizePetID(meta.ID)
	if id == "" && prefix != "" {
		id = sanitizePetID(strings.TrimSuffix(prefix, "/"))
	}
	if id == "" {
		base := strings.TrimSuffix(filepath.Base(zipPath), filepath.Ext(zipPath))
		id = sanitizePetID(base)
	}
	if id == "" || id == "nsgo-chan" {
		id = "custom-pet"
	}

	destDir := filepath.Join(petsDir, id)
	if err := os.RemoveAll(destDir); err != nil {
		return PetInfo{}, err
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return PetInfo{}, err
	}

	for _, f := range zr.File {
		clean := filepath.ToSlash(filepath.Clean(f.Name))
		if strings.HasPrefix(clean, "__MACOSX/") || !strings.HasPrefix(clean, prefix) {
			continue
		}
		rel := strings.TrimPrefix(clean, prefix)
		if rel == "" || rel == "." {
			continue
		}
		target := filepath.Join(destDir, filepath.FromSlash(rel))
		// Prevent zip-slip
		if !strings.HasPrefix(target, destDir+string(filepath.Separator)) && target != destDir {
			continue
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0o755)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return PetInfo{}, err
		}
		rc, err := f.Open()
		if err != nil {
			return PetInfo{}, err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = rc.Close()
			return PetInfo{}, err
		}
		_, copyErr := io.Copy(out, rc)
		_ = out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return PetInfo{}, copyErr
		}
	}

	pack, err := LoadPackDir(destDir, id)
	if err != nil {
		_ = os.RemoveAll(destDir)
		return PetInfo{}, err
	}
	return PetInfo{
		ID:          id,
		Name:        pack.Name,
		Description: pack.Description,
		Dir:         destDir,
	}, nil
}

// RemoveInstalledPet deletes an installed custom pet pack.
func RemoveInstalledPet(petsDir, id string) error {
	if petsDir == "" || id == "" || id == "nsgo-chan" {
		return fmt.Errorf("cannot remove built-in pet")
	}
	target := filepath.Join(petsDir, sanitizePetID(id))
	return os.RemoveAll(target)
}

func sanitizePetID(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
