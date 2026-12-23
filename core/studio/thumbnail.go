package studio

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// CaptureHTMLThumbnail renders an HTML artifact (including Three.js/WebGL, Slides,
// and Motion) using headless Chrome/Chromium with hardware GPU (Metal on macOS)
// and a real-time settle delay so loaders fade out before capture.
// Returns a downscaled PNG thumbnail (default 640×360).
func CaptureHTMLThumbnail(ctx context.Context, htmlPath string, outW, outH int) ([]byte, error) {
	if htmlPath == "" {
		return nil, fmt.Errorf("htmlPath is empty")
	}
	if _, err := os.Stat(htmlPath); err != nil {
		return nil, err
	}
	browser := findHeadlessBrowser()
	if browser == "" {
		return nil, fmt.Errorf("headless Chrome/Chromium not found")
	}
	if outW <= 0 {
		outW = 640
	}
	if outH <= 0 {
		outH = 360
	}

	raw, err := os.ReadFile(htmlPath)
	if err != nil {
		return nil, err
	}
	// Inject preserveDrawingBuffer shim + <base href> so relative assets resolve.
	injected := InjectStudioShim(raw, nil)
	baseDir := filepath.Dir(htmlPath)
	baseTag := fmt.Sprintf(`<base href="file://%s/">`, baseDir)
	s := string(injected)
	if !strings.Contains(strings.ToLower(s), "<base ") {
		lower := strings.ToLower(s)
		if idx := strings.Index(lower, "<head>"); idx >= 0 {
			pos := idx + len("<head>")
			s = s[:pos] + "\n" + baseTag + "\n" + s[pos:]
		} else {
			s = baseTag + "\n" + s
		}
	}

	tmpDir, err := os.MkdirTemp("", "forge-studio-thumb-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	tmpHTML := filepath.Join(tmpDir, "preview.html")
	if err := os.WriteFile(tmpHTML, []byte(s), 0o644); err != nil {
		return nil, err
	}
	profileDir := filepath.Join(tmpDir, "chrome-profile")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		return nil, err
	}

	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	// Prefer hardware Metal GPU on macOS so Three.js/WebGL finishes in seconds.
	args := []string{
		"--headless=new",
		"--no-sandbox",
		"--disable-background-networking",
		"--disable-extensions",
		"--hide-scrollbars",
		"--window-size=1280,720",
		"--remote-debugging-port=0",
		"--user-data-dir=" + profileDir,
	}
	if runtime.GOOS == "darwin" {
		args = append(args, "--use-gl=angle", "--use-angle=metal", "--enable-webgl", "--ignore-gpu-blocklist")
	} else {
		args = append(args, "--disable-gpu-sandbox", "--use-gl=angle", "--use-angle=swiftshader-webgl", "--enable-unsafe-swiftshader")
	}
	args = append(args, "file://"+tmpHTML)

	cmd := exec.CommandContext(runCtx, browser, args...)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start headless browser: %w", err)
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	// Wait for DevToolsActivePort written by Chrome.
	portFile := filepath.Join(profileDir, "DevToolsActivePort")
	var port string
	for i := 0; i < 100; i++ {
		if b, err := os.ReadFile(portFile); err == nil {
			sc := bufio.NewScanner(bytes.NewReader(b))
			if sc.Scan() {
				port = strings.TrimSpace(sc.Text())
				if port != "" {
					break
				}
			}
		}
		select {
		case <-runCtx.Done():
			return nil, runCtx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	if port == "" {
		return nil, fmt.Errorf("timed out waiting for DevToolsActivePort")
	}

	pageWS, err := waitForCDPPageWS(runCtx, port)
	if err != nil {
		return nil, err
	}

	// Real-time settle so Three.js loaders, WebGL shaders, and CSS fades complete.
	select {
	case <-runCtx.Done():
		return nil, runCtx.Err()
	case <-time.After(3200 * time.Millisecond):
	}

	pngBytes, err := cdpCaptureScreenshot(runCtx, pageWS)
	if err != nil {
		return nil, err
	}
	return resizePNGToBox(pngBytes, outW, outH)
}

func waitForCDPPageWS(ctx context.Context, port string) (string, error) {
	url := fmt.Sprintf("http://127.0.0.1:%s/json/list", port)
	for i := 0; i < 60; i++ {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			var targets []struct {
				Type                 string `json:"type"`
				WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
			}
			decErr := json.NewDecoder(resp.Body).Decode(&targets)
			resp.Body.Close()
			if decErr == nil {
				for _, t := range targets {
					if t.Type == "page" && t.WebSocketDebuggerURL != "" {
						return t.WebSocketDebuggerURL, nil
					}
				}
			}
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return "", fmt.Errorf("no CDP page target found on port %s", port)
}

func cdpCaptureScreenshot(ctx context.Context, wsURL string) ([]byte, error) {
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close(websocket.StatusNormalClosure, "")
	conn.SetReadLimit(32 * 1024 * 1024)

	payload := map[string]any{
		"id":     1,
		"method": "Page.captureScreenshot",
		"params": map[string]any{
			"format":      "png",
			"fromSurface": true,
		},
	}
	reqBytes, _ := json.Marshal(payload)
	if err := conn.Write(ctx, websocket.MessageText, reqBytes); err != nil {
		return nil, err
	}

	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return nil, err
		}
		var msg struct {
			ID     int `json:"id"`
			Result struct {
				Data string `json:"data"`
			} `json:"result"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(data, &msg); err != nil || msg.ID != 1 {
			continue
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("cdp screenshot error: %s", msg.Error.Message)
		}
		if msg.Result.Data == "" {
			return nil, fmt.Errorf("cdp returned empty screenshot")
		}
		return base64.StdEncoding.DecodeString(msg.Result.Data)
	}
}

func resizePNGToBox(raw []byte, dstW, dstH int) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return raw, nil
	}
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return raw, nil
	}
	if sw == dstW && sh == dstH {
		return raw, nil
	}

	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		sy0 := sb.Min.Y + y*sh/dstH
		sy1 := sb.Min.Y + (y+1)*sh/dstH
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		for x := 0; x < dstW; x++ {
			sx0 := sb.Min.X + x*sw/dstW
			sx1 := sb.Min.X + (x+1)*sw/dstW
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			var sr, sg, sbSum, sa, cnt uint64
			for sy := sy0; sy < sy1 && sy < sb.Max.Y; sy++ {
				for sx := sx0; sx < sx1 && sx < sb.Max.X; sx++ {
					r, g, b, a := src.At(sx, sy).RGBA()
					sr += uint64(r)
					sg += uint64(g)
					sbSum += uint64(b)
					sa += uint64(a)
					cnt++
				}
			}
			if cnt == 0 {
				continue
			}
			off := dst.PixOffset(x, y)
			dst.Pix[off] = uint8((sr / cnt) >> 8)
			dst.Pix[off+1] = uint8((sg / cnt) >> 8)
			dst.Pix[off+2] = uint8((sbSum / cnt) >> 8)
			dst.Pix[off+3] = uint8((sa / cnt) >> 8)
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return raw, nil
	}
	return buf.Bytes(), nil
}
