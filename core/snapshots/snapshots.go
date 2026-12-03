package snapshots

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Snapshot represents a saved point-in-time archive of a workspace directory.
type Snapshot struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Branch      string    `json:"branch,omitempty"`
	CommitSHA   string    `json:"commitSha,omitempty"`
	FileCount   int       `json:"fileCount"`
	SizeBytes   int64     `json:"sizeBytes"`
	CreatedAt   time.Time `json:"createdAt"`
}

// Manager creates, lists, restores, and deletes workspace snapshots under .forge/snapshots.
type Manager struct {
	WorkspaceRoot string
}

// NewManager returns a snapshot manager rooted at workspaceRoot.
func NewManager(workspaceRoot string) *Manager {
	return &Manager{WorkspaceRoot: workspaceRoot}
}

func (m *Manager) storeDir() string {
	return filepath.Join(m.WorkspaceRoot, ".forge", "snapshots")
}

func (m *Manager) metaPath(id string) string {
	return filepath.Join(m.storeDir(), id+".json")
}

func (m *Manager) archivePath(id string) string {
	return filepath.Join(m.storeDir(), id+".tar.gz")
}

// List returns all saved snapshots ordered newest-first.
func (m *Manager) List() ([]Snapshot, error) {
	if strings.TrimSpace(m.WorkspaceRoot) == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(m.storeDir())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Snapshot
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(m.storeDir(), entry.Name()))
		if err != nil {
			continue
		}
		var snap Snapshot
		if err := json.Unmarshal(data, &snap); err != nil {
			continue
		}
		out = append(out, snap)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// Create captures the current workspace files (excluding VCS and build caches) into a snapshot.
func (m *Manager) Create(name, description string) (Snapshot, error) {
	if strings.TrimSpace(m.WorkspaceRoot) == "" {
		return Snapshot{}, fmt.Errorf("workspace root is empty")
	}
	if err := os.MkdirAll(m.storeDir(), 0o755); err != nil {
		return Snapshot{}, err
	}
	now := time.Now()
	id := fmt.Sprintf("snap-%d", now.UnixNano())
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		trimmedName = "Snapshot " + now.Format("Jan 02 15:04")
	}

	archiveFile := m.archivePath(id)
	f, err := os.Create(archiveFile)
	if err != nil {
		return Snapshot{}, err
	}
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)

	fileCount := 0
	walkErr := filepath.WalkDir(m.WorkspaceRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(m.WorkspaceRoot, path)
		if err != nil || rel == "." {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if d.IsDir() {
			if shouldSkipDir(d.Name(), relSlash) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return nil
		}
		hdr.Name = relSlash
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		src, err := os.Open(path)
		if err != nil {
			return nil
		}
		_, copyErr := io.Copy(tw, src)
		_ = src.Close()
		if copyErr != nil {
			return copyErr
		}
		fileCount++
		return nil
	})

	_ = tw.Close()
	_ = gw.Close()
	_ = f.Close()
	if walkErr != nil {
		_ = os.Remove(archiveFile)
		return Snapshot{}, walkErr
	}

	var sizeBytes int64
	if st, err := os.Stat(archiveFile); err == nil {
		sizeBytes = st.Size()
	}
	branch, sha := gitHeadInfo(m.WorkspaceRoot)
	snap := Snapshot{
		ID:          id,
		Name:        trimmedName,
		Description: strings.TrimSpace(description),
		Branch:      branch,
		CommitSHA:   sha,
		FileCount:   fileCount,
		SizeBytes:   sizeBytes,
		CreatedAt:   now,
	}
	metaBytes, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		_ = os.Remove(archiveFile)
		return Snapshot{}, err
	}
	if err := os.WriteFile(m.metaPath(id), metaBytes, 0o644); err != nil {
		_ = os.Remove(archiveFile)
		return Snapshot{}, err
	}
	return snap, nil
}

// Restore extracts a saved snapshot back into the workspace root.
func (m *Manager) Restore(id string) error {
	if strings.TrimSpace(m.WorkspaceRoot) == "" {
		return fmt.Errorf("workspace root is empty")
	}
	archiveFile := m.archivePath(id)
	f, err := os.Open(archiveFile)
	if err != nil {
		return err
	}
	defer f.Close()

	gr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gr.Close()

	tr := tar.NewReader(gr)
	cleanRoot := filepath.Clean(m.WorkspaceRoot)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		target := filepath.Clean(filepath.Join(cleanRoot, filepath.FromSlash(hdr.Name)))
		if target != cleanRoot && !strings.HasPrefix(target, cleanRoot+string(filepath.Separator)) {
			continue
		}
		if hdr.Typeflag == tar.TypeDir {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode)&0o777)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, tr)
		_ = out.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}

// Delete removes a snapshot's metadata and archive files.
func (m *Manager) Delete(id string) error {
	_ = os.Remove(m.archivePath(id))
	err := os.Remove(m.metaPath(id))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func shouldSkipDir(name, relSlash string) bool {
	switch name {
	case ".git", "node_modules", "target", "dist", "build", ".next", ".venv", "__pycache__":
		return true
	}
	return relSlash == ".forge/snapshots" || strings.HasPrefix(relSlash, ".forge/snapshots/")
}

func gitHeadInfo(root string) (string, string) {
	branchCmd := exec.Command("git", "-C", root, "rev-parse", "--abbrev-ref", "HEAD")
	branchOut, err := branchCmd.Output()
	if err != nil {
		return "", ""
	}
	shaCmd := exec.Command("git", "-C", root, "rev-parse", "--short", "HEAD")
	shaOut, _ := shaCmd.Output()
	return strings.TrimSpace(string(branchOut)), strings.TrimSpace(string(shaOut))
}
