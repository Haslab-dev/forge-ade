package studio

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ExportFormat identifies supported Studio v2 export targets.
type ExportFormat string

const (
	ExportFormatHTMLSelfContained ExportFormat = "html_bundle"
	ExportFormatZIPBundle         ExportFormat = "zip_bundle"
	ExportFormatPNG               ExportFormat = "png"
	ExportFormatJPEG              ExportFormat = "jpeg"
	ExportFormatWebP              ExportFormat = "webp"
	ExportFormatLayeredZIP        ExportFormat = "layered_zip"
	ExportFormatPDF               ExportFormat = "pdf"
	ExportFormatMP4               ExportFormat = "mp4"
	ExportFormatGIF               ExportFormat = "gif"
)

// ExportCapabilities reports which optional CLI tools are installed for export.
type ExportCapabilities struct {
	HasFFmpeg          bool
	HasHeadlessBrowser bool
	FFmpegPath         string
	BrowserPath        string
}

// DetectExportCapabilities checks PATH for ffmpeg and headless Chromium.
func DetectExportCapabilities() ExportCapabilities {
	caps := ExportCapabilities{
		BrowserPath: findHeadlessBrowser(),
	}
	caps.HasHeadlessBrowser = caps.BrowserPath != ""
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		caps.HasFFmpeg = true
		caps.FFmpegPath = p
	}
	return caps
}

// ExportBundleZIP zips an entire Studio v2 artifact bundle directory to destPath.
func ExportBundleZIP(bundleDir, destPath string) error {
	if bundleDir == "" || destPath == "" {
		return fmt.Errorf("bundleDir and destPath are required")
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	outFile, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer outFile.Close()

	zw := zip.NewWriter(outFile)
	defer zw.Close()

	return filepath.WalkDir(bundleDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(bundleDir, path)
		if err != nil {
			return err
		}
		w, err := zw.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(w, f)
		return err
	})
}

// ExportSelfContainedHTML writes a standalone HTML file with current params.json
// baked directly into window.__STUDIO_PARAMS__.
func ExportSelfContainedHTML(store *StudioStore, id, destPath string) error {
	if store == nil {
		return fmt.Errorf("studio store is nil")
	}
	htmlPath := store.EntryHTMLPath(id)
	raw, err := os.ReadFile(htmlPath)
	if err != nil {
		return err
	}
	var params []StudioParamDef
	if p, err := store.ReadParams(id); err == nil {
		params = p
	}
	var injected []byte
	if m, err := store.Get(id); err == nil && m.Kind == KindMotion {
		injected = InjectMotionRuntime(raw, params)
	} else {
		injected = InjectStudioShim(raw, params)
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(destPath, injected, 0o644)
}

// ExportToRepo copies the active artifact's current/ files (or Paint cover)
// into a target folder inside the active workspace repository so Git tracks it.
func ExportToRepo(store *StudioStore, id, targetDir string) ([]string, error) {
	if store == nil {
		return nil, fmt.Errorf("studio store is nil")
	}
	m, err := store.Get(id)
	if err != nil {
		return nil, err
	}
	dest := filepath.Join(targetDir, m.Slug)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return nil, err
	}
	var copied []string
	if m.Kind == KindPaint {
		if data, err := os.ReadFile(store.CoverPath(id)); err == nil {
			out := filepath.Join(dest, m.Slug+".png")
			if err := os.WriteFile(out, data, 0o644); err == nil {
				copied = append(copied, out)
			}
		}
		metaBytes, _ := json.MarshalIndent(m, "", "  ")
		metaPath := filepath.Join(dest, "artifact.json")
		if err := os.WriteFile(metaPath, metaBytes, 0o644); err == nil {
			copied = append(copied, metaPath)
		}
		return copied, nil
	}

	curDir := filepath.Join(store.ArtifactDir(id), "current")
	err = filepath.WalkDir(curDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(curDir, path)
		if err != nil {
			return err
		}
		out := filepath.Join(dest, rel)
		if err := copyFileIfExists(path, out); err == nil {
			copied = append(copied, out)
		}
		return nil
	})
	return copied, err
}

// ExportAnimatedGIF converts a source MP4/WebM (or motion HTML) into a 720p/24fps GIF via ffmpeg.
func ExportAnimatedGIF(ctx context.Context, srcPath, destPath string) error {
	caps := DetectExportCapabilities()
	if !caps.HasFFmpeg {
		return fmt.Errorf("ffmpeg is not installed (install via 'brew install ffmpeg' to export GIF/MP4)")
	}
	inputPath := srcPath
	lower := strings.ToLower(srcPath)
	if strings.HasSuffix(lower, ".html") || strings.HasSuffix(lower, ".htm") {
		tmpMP4 := filepath.Join(os.TempDir(), "forgeade-gif-src.mp4")
		if err := ExportMotionToMP4(ctx, srcPath, tmpMP4, 6, 24); err != nil {
			return err
		}
		defer os.Remove(tmpMP4)
		inputPath = tmpMP4
	}
	cmd := exec.CommandContext(ctx, caps.FFmpegPath,
		"-y", "-i", inputPath,
		"-vf", "fps=24,scale=1280:-1:flags=lanczos",
		destPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("gif export failed: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
