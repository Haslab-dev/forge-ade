package ui

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/editor"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	xdraw "golang.org/x/image/draw"
)

// isImageOrSVG returns true if the file is a viewable image or vector SVG.
func isImageOrSVG(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".png") ||
		strings.HasSuffix(lower, ".jpg") ||
		strings.HasSuffix(lower, ".jpeg") ||
		strings.HasSuffix(lower, ".gif") ||
		strings.HasSuffix(lower, ".webp") ||
		strings.HasSuffix(lower, ".bmp") ||
		strings.HasSuffix(lower, ".ico") ||
		strings.HasSuffix(lower, ".svg") ||
		strings.HasSuffix(lower, ".tiff") ||
		strings.HasSuffix(lower, ".tif") ||
		strings.HasSuffix(lower, ".avif")
}

// isSVG reports whether the filename ends with .svg.
func isSVG(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".svg")
}

// cachedImage keeps decoded image/SVG state in memory to prevent re-decoding every frame.
type cachedImage struct {
	fullPath      string
	modTime       int64
	statCheckedAt time.Time
	src           ui.ImageSource
	width         int
	height        int
	size          int64
	format        string
	err           error
	// loading marks a placeholder returned while the background decode is
	// still in flight (see getImage).
	loading bool
}

const imageStatTTL = 2 * time.Second

// imageCacheCap bounds the decoded-image cache; decoded bitmaps are the
// largest objects the app keeps, so an unbounded map grows without limit.
const imageCacheCap = 12

// imageLRUState tracks insertion/recency order for the image cache, plus the
// set of in-flight background decodes. The cache map itself stays
// UI-thread-only (getImage reads/writes it on the render thread, and async
// decodes publish into it via runOnUI), but the pending-decode set is
// touched from decode completions too, so it shares the LRU's mutex.
var (
	imageLRUMu          sync.Mutex
	imageLRUOrder       []string
	pendingImageDecodes = make(map[string]bool)
)

// imageCacheTouch records a use (move-to-front) and evicts the
// oldest-inserted entries beyond the cap.
func imageCacheTouch(cache map[string]*cachedImage, fullPath string) {
	imageLRUMu.Lock()
	defer imageLRUMu.Unlock()
	for i, p := range imageLRUOrder {
		if p == fullPath {
			imageLRUOrder = append(imageLRUOrder[:i], imageLRUOrder[i+1:]...)
			break
		}
	}
	imageLRUOrder = append([]string{fullPath}, imageLRUOrder...)
	for len(imageLRUOrder) > imageCacheCap {
		evict := imageLRUOrder[len(imageLRUOrder)-1]
		imageLRUOrder = imageLRUOrder[:len(imageLRUOrder)-1]
		delete(cache, evict)
	}
}

// imageDecodeStart marks fullPath as decoding; reports false when a decode
// for this path is already in flight (bounded: at most one worker per path).
func imageDecodeStart(fullPath string) bool {
	imageLRUMu.Lock()
	defer imageLRUMu.Unlock()
	if pendingImageDecodes[fullPath] {
		return false
	}
	pendingImageDecodes[fullPath] = true
	return true
}

// imageDecodeDone clears the in-flight decode marker for fullPath.
func imageDecodeDone(fullPath string) {
	imageLRUMu.Lock()
	defer imageLRUMu.Unlock()
	delete(pendingImageDecodes, fullPath)
}

// decodeImageFile reads and decodes the image at fullPath into a cache
// entry. Pure function over the file: touches no cache or LRU state, so it
// is safe on the background decode goroutine (the CPU-only decode work in
// mygo uploads to the GPU lazily at draw time, not during decode).
func decodeImageFile(fullPath string) *cachedImage {
	return decodeImageFileMaxDim(fullPath, 0)
}

func downscaleImageIfNeeded(img image.Image, maxDim int) image.Image {
	if maxDim <= 0 || img == nil {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxDim && h <= maxDim || w <= 0 || h <= 0 {
		return img
	}
	nw, nh := w, h
	if w >= h {
		nw = maxDim
		nh = max(1, h*maxDim/w)
	} else {
		nh = maxDim
		nw = max(1, w*maxDim/h)
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, xdraw.Src, nil)
	return dst
}

func decodeImageFileMaxDim(fullPath string, maxDim int) *cachedImage {
	info, err := os.Stat(fullPath)
	if err != nil {
		return &cachedImage{fullPath: fullPath, statCheckedAt: time.Now(), err: err}
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return &cachedImage{fullPath: fullPath, statCheckedAt: time.Now(), err: err}
	}

	ci := &cachedImage{
		fullPath:      fullPath,
		modTime:       info.ModTime().UnixNano(),
		statCheckedAt: time.Now(),
		size:          info.Size(),
	}

	lower := strings.ToLower(fullPath)
	detected := detectImageFormat(data, fullPath)
	if strings.HasSuffix(lower, ".svg") && detected == "SVG" {
		ci.format = "SVG"
		svg, sErr := ui.ParseSVG(data)
		if sErr == nil && svg != nil {
			ci.src = svg
			sw, sh := svg.Size()
			ci.width = int(sw)
			ci.height = int(sh)
		} else {
			// Fallback decode
			src, dErr := ui.DecodeImage(data)
			if dErr == nil && src != nil {
				ci.src = src
			} else {
				ci.err = sErr
			}
		}
	} else {
		if maxDim > 0 {
			if decoded, _, dErr := image.Decode(bytes.NewReader(data)); dErr == nil && decoded != nil {
				b := decoded.Bounds()
				if b.Dx() > maxDim || b.Dy() > maxDim {
					scaled := downscaleImageIfNeeded(decoded, maxDim)
					bmp := ui.NewBitmap(scaled)
					ci.src = bmp
					ci.width, ci.height = bmp.Size()
					ci.format = detected
					return ci
				}
			}
		}
		// Bitmaps: PNG, JPEG, GIF, WebP, BMP, ICO (sniffed by magic bytes so e.g. JPEG inside .png decodes cleanly)
		bmp, bErr := ui.DecodeBitmap(data)
		if bErr == nil && bmp != nil {
			ci.src = bmp
			ci.width, ci.height = bmp.Size()
			ci.format = detected
		} else {
			// Fallback to DecodeImage
			src, dErr := ui.DecodeImage(data)
			if dErr == nil && src != nil {
				ci.src = src
				ci.format = detected
			} else {
				ci.err = bErr
			}
		}
	}

	return ci
}

// detectImageFormat sniffs actual file magic bytes first so mismatched
// extensions (e.g. JPEG data stored in a .png file) report and decode accurately.
func detectImageFormat(data []byte, fullPath string) string {
	switch {
	case len(data) > 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return "PNG"
	case len(data) > 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return "JPEG"
	case len(data) > 4 && string(data[:3]) == "GIF":
		return "GIF"
	case len(data) > 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "WEBP"
	case len(data) > 2 && string(data[:2]) == "BM":
		return "BMP"
	}
	trimmed := bytes.TrimSpace(data)
	if bytes.HasPrefix(trimmed, []byte("<svg")) || (bytes.HasPrefix(trimmed, []byte("<?xml")) && bytes.Contains(trimmed[:min(len(trimmed), 256)], []byte("<svg"))) {
		return "SVG"
	}
	lower := strings.ToLower(fullPath)
	if strings.HasSuffix(lower, ".ico") {
		return "ICO"
	}
	if ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(fullPath), ".")); ext != "" {
		return ext
	}
	return "IMAGE"
}

// getImage returns the cached decoded image for fullPath, or a loading
// placeholder after kicking one bounded background decode. The old code ran
// os.ReadFile plus the full decode inline on a cache miss, stalling the
// frame for hundreds of milliseconds on large images (and again whenever
// the file's modTime changed). Decode results (including decode errors, so
// a broken file never re-kicks a decode every frame) publish back into the
// cache through runOnUI, which also triggers a fresh frame. The cache map is
// only ever touched on the UI thread — render reads here, publish in the
// runOnUI callback — so no locking beyond the shared LRU/pending guards is
// needed.
func (a *AppUI) getImage(fullPath string) *cachedImage {
	return a.getImageScaled(fullPath, 0)
}

// getImageScaled behaves like getImage, optionally downscaling raster bitmaps
// whose longest edge exceeds maxDim (used for 4K wallpapers and tiny sidebar/bot icons).
func (a *AppUI) getImageScaled(fullPath string, maxDim int) *cachedImage {
	return a.getImageScaledBlurred(fullPath, maxDim, 0)
}

// getImageScaledBlurred behaves like getImageScaled and, when blurSigma > 0,
// pre-blurs the downscaled raster off-thread once per (path, mtime, blur) so
// renderWindowBackground draws a single GPU quad with zero per-frame blur passes.
func (a *AppUI) getImageScaledBlurred(fullPath string, maxDim int, blurSigma float32) *cachedImage {
	if blurSigma < 0 {
		blurSigma = 0
	}
	// Quantize sigma to 0.5 DIP steps to keep slider drags cache-friendly.
	blurStep := int(blurSigma*2 + 0.5)
	if a.imageCache == nil {
		a.imageCache = make(map[string]*cachedImage)
	}
	cacheKey := fullPath
	if maxDim > 0 || blurStep > 0 {
		cacheKey = fmt.Sprintf("%s#max=%d#blur=%d", fullPath, maxDim, blurStep)
	}
	now := time.Now()
	if cached, ok := a.imageCache[cacheKey]; ok && (cached.src != nil || cached.err != nil) &&
		now.Sub(cached.statCheckedAt) < imageStatTTL {
		imageCacheTouch(a.imageCache, cacheKey)
		return cached
	}
	info, err := os.Stat(fullPath)
	if err != nil {
		ci := &cachedImage{fullPath: fullPath, statCheckedAt: now, err: err}
		a.imageCache[cacheKey] = ci
		imageCacheTouch(a.imageCache, cacheKey)
		return ci
	}
	mod := info.ModTime().UnixNano()
	if cached, ok := a.imageCache[cacheKey]; ok && cached.modTime == mod && (cached.src != nil || cached.err != nil) {
		cached.statCheckedAt = now
		imageCacheTouch(a.imageCache, cacheKey)
		return cached
	}

	// Cache miss (or stale modTime): decode off-thread. Until the result is
	// published, hand back a loading placeholder so the frame stays cheap.
	if imageDecodeStart(cacheKey) {
		sigma := float32(blurStep) / 2
		go func() {
			ci := decodeImageFileMaxDimBlur(fullPath, maxDim, sigma)
			a.runOnUI(func() {
				imageDecodeDone(cacheKey)
				if a.imageCache == nil {
					a.imageCache = make(map[string]*cachedImage)
				}
				ci.statCheckedAt = time.Now()
				a.imageCache[cacheKey] = ci
				imageCacheTouch(a.imageCache, cacheKey)
				a.invalidateUI()
			})
		}()
	}
	return &cachedImage{fullPath: fullPath, modTime: mod, loading: true}
}

func decodeImageFileMaxDimBlur(fullPath string, maxDim int, blurSigma float32) *cachedImage {
	targetDim := maxDim
	if blurSigma > 0 && (targetDim <= 0 || targetDim > 640) {
		targetDim = 640
	}
	if blurSigma > 0 {
		// Blurred backgrounds need raw RGBA pixels, which ui.Bitmap does not
		// expose. Decode the file once here and build the blurred bitmap
		// directly, instead of decoding it twice (Bitmap pass + blur pass).
		return decodeImageBlurred(fullPath, targetDim, blurSigma)
	}
	return decodeImageFileMaxDim(fullPath, targetDim)
}

// decodeImageBlurred decodes the file a single time, downscales to maxDim,
// applies the pre-blur, and wraps the result in a ui.Bitmap.
func decodeImageBlurred(fullPath string, maxDim int, blurSigma float32) *cachedImage {
	info, err := os.Stat(fullPath)
	if err != nil {
		return &cachedImage{fullPath: fullPath, statCheckedAt: time.Now(), err: err}
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return &cachedImage{fullPath: fullPath, statCheckedAt: time.Now(), err: err}
	}
	ci := &cachedImage{
		fullPath:      fullPath,
		modTime:       info.ModTime().UnixNano(),
		statCheckedAt: time.Now(),
		size:          info.Size(),
	}
	if strings.HasSuffix(strings.ToLower(fullPath), ".svg") {
		// Vector art: no blur pass, hand it through untouched.
		if svg, sErr := ui.ParseSVG(data); sErr == nil && svg != nil {
			ci.format = "SVG"
			ci.src = svg
			w, h := svg.Size()
			ci.width, ci.height = int(w), int(h)
		} else {
			ci.err = sErr
		}
		return ci
	}
	decoded, _, dErr := image.Decode(bytes.NewReader(data))
	if dErr != nil || decoded == nil {
		ci.err = dErr
		return ci
	}
	decoded = downscaleImageIfNeeded(decoded, maxDim)
	src, ok := decoded.(*image.RGBA)
	if !ok || src == nil {
		b := decoded.Bounds()
		rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		xdraw.Draw(rgba, rgba.Bounds(), decoded, b.Min, xdraw.Src)
		src = rgba
	}
	// Scale blur radius relative to the 640px working resolution (~1440px window reference).
	radius := int(blurSigma*(float32(src.Bounds().Dx())/1440.0)*1.35 + 0.5)
	if radius < 1 {
		radius = 1
	}
	if radius > 48 {
		radius = 48
	}
	blurred := blurRGBASeparable(src, radius)
	bmp := ui.NewBitmap(blurred)
	ci.src = bmp
	ci.width, ci.height = bmp.Size()
	ci.format = strings.ToUpper(strings.TrimPrefix(filepath.Ext(fullPath), "."))
	return ci
}

// blurRGBASeparable applies 3 passes of an O(W*H) edge-clamped separable box blur
// on src to closely approximate a Gaussian blur without per-frame GPU passes.
func blurRGBASeparable(src *image.RGBA, radius int) *image.RGBA {
	if src == nil || radius <= 0 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 1 || h <= 1 {
		return src
	}
	cur := image.NewRGBA(image.Rect(0, 0, w, h))
	tmp := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		copy(cur.Pix[y*cur.Stride:y*cur.Stride+w*4], src.Pix[(b.Min.Y+y)*src.Stride+b.Min.X*4:(b.Min.Y+y)*src.Stride+(b.Min.X+w)*4])
	}
	div := 2*radius + 1
	for pass := 0; pass < 3; pass++ {
		// Horizontal pass: cur -> tmp
		for y := 0; y < h; y++ {
			rowIn := cur.Pix[y*cur.Stride:]
			rowOut := tmp.Pix[y*tmp.Stride:]
			var sr, sg, sb, sa int
			for k := -radius; k <= radius; k++ {
				xk := k
				if xk < 0 {
					xk = 0
				} else if xk >= w {
					xk = w - 1
				}
				off := xk * 4
				sr += int(rowIn[off])
				sg += int(rowIn[off+1])
				sb += int(rowIn[off+2])
				sa += int(rowIn[off+3])
			}
			for x := 0; x < w; x++ {
				outOff := x * 4
				rowOut[outOff] = uint8(sr / div)
				rowOut[outOff+1] = uint8(sg / div)
				rowOut[outOff+2] = uint8(sb / div)
				rowOut[outOff+3] = uint8(sa / div)

				xAdd := x + radius + 1
				if xAdd >= w {
					xAdd = w - 1
				}
				xRem := x - radius
				if xRem < 0 {
					xRem = 0
				}
				addOff, remOff := xAdd*4, xRem*4
				sr += int(rowIn[addOff]) - int(rowIn[remOff])
				sg += int(rowIn[addOff+1]) - int(rowIn[remOff+1])
				sb += int(rowIn[addOff+2]) - int(rowIn[remOff+2])
				sa += int(rowIn[addOff+3]) - int(rowIn[remOff+3])
			}
		}
		// Vertical pass: tmp -> cur
		for x := 0; x < w; x++ {
			var sr, sg, sb, sa int
			for k := -radius; k <= radius; k++ {
				yk := k
				if yk < 0 {
					yk = 0
				} else if yk >= h {
					yk = h - 1
				}
				off := yk*tmp.Stride + x*4
				sr += int(tmp.Pix[off])
				sg += int(tmp.Pix[off+1])
				sb += int(tmp.Pix[off+2])
				sa += int(tmp.Pix[off+3])
			}
			for y := 0; y < h; y++ {
				outOff := y*cur.Stride + x*4
				cur.Pix[outOff] = uint8(sr / div)
				cur.Pix[outOff+1] = uint8(sg / div)
				cur.Pix[outOff+2] = uint8(sb / div)
				cur.Pix[outOff+3] = uint8(sa / div)

				yAdd := y + radius + 1
				if yAdd >= h {
					yAdd = h - 1
				}
				yRem := y - radius
				if yRem < 0 {
					yRem = 0
				}
				addOff, remOff := yAdd*tmp.Stride+x*4, yRem*tmp.Stride+x*4
				sr += int(tmp.Pix[addOff]) - int(tmp.Pix[remOff])
				sg += int(tmp.Pix[addOff+1]) - int(tmp.Pix[remOff+1])
				sb += int(tmp.Pix[addOff+2]) - int(tmp.Pix[remOff+2])
				sa += int(tmp.Pix[addOff+3]) - int(tmp.Pix[remOff+3])
			}
		}
	}
	return cur
}

// formatByteSize formats byte counts into human-readable strings.
func formatByteSize(sz int64) string {
	switch {
	case sz <= 0:
		return ""
	case sz < 1024:
		return fmt.Sprintf("%d B", sz)
	case sz < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(sz)/1024)
	default:
		return fmt.Sprintf("%.2f MB", float64(sz)/(1024*1024))
	}
}

// renderImageViewer renders a full-featured Image & SVG Viewer with zoom, background canvas toggles,
// dimensions, file size, system launcher, and SVG Code/Preview switcher.
func (a *AppUI) renderImageViewer(c *ui.Context, tc theme.ThemeColors, fullPath, relPath string, doc *editor.OpenDocument, isSidePreview bool) {
	ci := a.getImage(fullPath)

	// Ensure maps initialized
	if a.ImageZoom == nil {
		a.ImageZoom = make(map[string]float32)
	}
	if a.ImageFitMode == nil {
		a.ImageFitMode = make(map[string]bool)
	}
	if a.ImageBgStyle == nil {
		a.ImageBgStyle = make(map[string]string)
	}
	if a.SVGViewMode == nil {
		a.SVGViewMode = make(map[string]string)
	}

	bgStyle := a.ImageBgStyle[fullPath]
	if bgStyle == "" {
		bgStyle = "grid" // default
	}

	zoom := a.ImageZoom[fullPath]
	if zoom <= 0 {
		if isSidePreview {
			a.ImageFitMode[fullPath] = true
			zoom = 1.0
		} else {
			zoom = 1.0
		}
		a.ImageZoom[fullPath] = zoom
	}

	fitMode := a.ImageFitMode[fullPath]

	ui.Column(c).Grow(1).FillHeight().Background(tc.Canvas).Children(func() {
		// 1. Image Viewer Toolbar
		ui.Row(c).Height(38).Padding(0, 12).Gap(8).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
			ui.Icon(c, icons.TablerPhoto).Width(15).Height(15).TextColor(tc.Accent)
			ui.Text(c, filepath.Base(relPath)).FontSize(12).FontWeight(600).SingleLine()

			if ci.format != "" {
				Badge(c, tc, ci.format, tc.Accent)
			}

			// Dimensions & file size (skip in narrow side preview; footer already displays them)
			if !isSidePreview {
				if ci.width > 0 && ci.height > 0 {
					dimText := fmt.Sprintf("%d × %d px", ci.width, ci.height)
					ui.Text(c, dimText).FontSize(11).TextColor(tc.TextMuted).NoWrap().Shrink(0)
				}
				if sz := formatByteSize(ci.size); sz != "" {
					ui.Text(c, sz).FontSize(11).TextColor(tc.TextMuted).NoWrap().Shrink(0)
				}
			}

			// SVG View Mode Switcher: [Preview | Code]
			if isSVG(relPath) {
				ui.Row(c).Height(24).Radius(5).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).
					Padding(2, 2).Gap(2).AlignItems(ui.Center).Children(func() {
					prevBtn := ui.Row(c.Key("svg-tab-prev")).Height(20).Radius(4).Padding(0, 7).Gap(4).AlignItems(ui.Center)
					if a.SVGViewMode[fullPath] != "code" {
						prevBtn.Background(tc.Accent.Alpha(0.18))
						prevBtn.Children(func() {
							ui.Icon(c, icons.TablerEye).Width(11).Height(11).TextColor(tc.Accent)
							ui.Text(c, "Preview").FontSize(10).FontWeight(600).TextColor(tc.Accent)
						})
					} else {
						prevBtn.Children(func() {
							ui.Icon(c, icons.TablerEye).Width(11).Height(11).TextColor(tc.TextMuted)
							ui.Text(c, "Preview").FontSize(10).TextColor(tc.TextMuted)
						})
						if prevBtn.Clicked() {
							a.SVGViewMode[fullPath] = "preview"
						}
					}

					codeBtn := ui.Row(c.Key("svg-tab-code")).Height(20).Radius(4).Padding(0, 7).Gap(4).AlignItems(ui.Center)
					if a.SVGViewMode[fullPath] == "code" {
						codeBtn.Background(tc.Accent.Alpha(0.18))
						codeBtn.Children(func() {
							ui.Icon(c, icons.TablerCode).Width(11).Height(11).TextColor(tc.Accent)
							ui.Text(c, "Code").FontSize(10).FontWeight(600).TextColor(tc.Accent)
						})
					} else {
						codeBtn.Children(func() {
							ui.Icon(c, icons.TablerCode).Width(11).Height(11).TextColor(tc.TextMuted)
							ui.Text(c, "Code").FontSize(10).TextColor(tc.TextMuted)
						})
						if codeBtn.Clicked() {
							a.SVGViewMode[fullPath] = "code"
						}
					}
				})
			}

			ui.Box(c).Grow(1)

			// Zoom Controls: [-] [Zoom %] [+] [Fit]
			ui.Row(c).Height(26).Radius(6).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).
				Padding(0, 4).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
				// Zoom Out
				zoomOut := ui.Row(c.Key("img-zoom-out")).Size(22, 22).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
				zoomOut.Children(func() {
					ui.Icon(c, icons.TablerZoomOut).Width(12).Height(12).TextColor(tc.IconMuted)
				})
				if zoomOut.Hovered() {
					zoomOut.Background(tc.Text.Alpha(0.06))
				}
				if zoomOut.Clicked() {
					a.ImageFitMode[fullPath] = false
					if zoom > 0.25 {
						a.ImageZoom[fullPath] = zoom - 0.25
					}
				}

				// Zoom label / Reset to 100%
				zoomLabel := "Fit"
				if !fitMode {
					zoomLabel = fmt.Sprintf("%d%%", int(zoom*100+0.5))
				}
				zoomPill := ui.Row(c.Key("img-zoom-reset")).Height(20).Radius(4).Padding(0, 6).AlignItems(ui.Center)
				zoomPill.Children(func() {
					ui.Text(c, zoomLabel).FontSize(10).FontWeight(600).TextColor(tc.Text)
				})
				if zoomPill.Hovered() {
					zoomPill.Background(tc.Text.Alpha(0.06))
				}
				if zoomPill.Clicked() {
					a.ImageFitMode[fullPath] = false
					a.ImageZoom[fullPath] = 1.0
				}

				// Zoom In
				zoomIn := ui.Row(c.Key("img-zoom-in")).Size(22, 22).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
				zoomIn.Children(func() {
					ui.Icon(c, icons.TablerZoomIn).Width(12).Height(12).TextColor(tc.IconMuted)
				})
				if zoomIn.Hovered() {
					zoomIn.Background(tc.Text.Alpha(0.06))
				}
				if zoomIn.Clicked() {
					a.ImageFitMode[fullPath] = false
					if zoom < 10.0 {
						a.ImageZoom[fullPath] = zoom + 0.25
					}
				}

				// Fit Toggle
				fitBtn := ui.Row(c.Key("img-fit-btn")).Height(20).Radius(4).Padding(0, 6).AlignItems(ui.Center)
				if fitMode {
					fitBtn.Background(tc.Accent.Alpha(0.18))
					fitBtn.Children(func() {
						ui.Text(c, "Fit").FontSize(10).FontWeight(600).TextColor(tc.Accent)
					})
				} else {
					fitBtn.Children(func() {
						ui.Text(c, "Fit").FontSize(10).TextColor(tc.TextMuted)
					})
				}
				if fitBtn.Hovered() && !fitMode {
					fitBtn.Background(tc.Text.Alpha(0.06))
				}
				if fitBtn.Clicked() {
					a.ImageFitMode[fullPath] = !fitMode
				}
			})

			// Background Canvas Toggle: [Grid / Dark / Light]
			bgBtn := ui.Row(c.Key("img-bg-btn")).Height(26).Radius(6).Padding(0, 8).Gap(4).AlignItems(ui.Center).Shrink(0).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
			bgBtn.Children(func() {
				label := "Grid"
				switch bgStyle {
				case "dark":
					label = "Dark"
				case "light":
					label = "Light"
				}
				ui.Text(c, "Bg: "+label).FontSize(10).FontWeight(500).TextColor(tc.TextMuted).NoWrap()
			})
			if bgBtn.Hovered() {
				bgBtn.Background(tc.SurfaceRaised)
			}
			if bgBtn.Clicked() {
				switch bgStyle {
				case "grid":
					a.ImageBgStyle[fullPath] = "dark"
				case "dark":
					a.ImageBgStyle[fullPath] = "light"
				case "light":
					a.ImageBgStyle[fullPath] = "grid"
				default:
					a.ImageBgStyle[fullPath] = "grid"
				}
			}

			// Open in Default App
			openAppBtn := ui.Row(c.Key("img-open-app")).Height(26).Radius(6).Padding(0, 8).Gap(4).AlignItems(ui.Center).Shrink(0).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
			openAppBtn.Children(func() {
				ui.Icon(c, icons.TablerExternalLink).Width(12).Height(12).TextColor(tc.IconMuted)
				ui.Text(c, "Open").FontSize(10).FontWeight(500).NoWrap()
			})
			if openAppBtn.Hovered() {
				openAppBtn.Background(tc.SurfaceRaised)
			}
			if openAppBtn.Clicked() {
				_ = mygo.Shell.OpenPath(fullPath)
			}

			// In Right Panel Preview: "Open in Editor" link
			if isSidePreview {
				openInEditorBtn := ui.Row(c.Key("img-open-in-editor")).Height(26).Radius(6).Padding(0, 8).Gap(4).AlignItems(ui.Center).Shrink(0).
					Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.3))
				openInEditorBtn.Children(func() {
					ui.Text(c, "Open in Editor").FontSize(10).FontWeight(600).TextColor(tc.Accent).NoWrap()
				})
				if openInEditorBtn.Hovered() {
					openInEditorBtn.Background(tc.Accent.Alpha(0.2))
				}
				if openInEditorBtn.Clicked() {
					a.setMode(ModeEditor)
					_, _ = a.Editor.OpenFile(fullPath, relPath)
				}
			}
		})

		// 2. Interactive Image Canvas. Backdrops come from the active theme's
		// semantic tokens (never raw hex): canvas for the default grid tone,
		// the code background for the dark swatch, the overlay surface for
		// the light swatch — whatever the current palette defines them to be.
		canvasBg := tc.Canvas
		switch bgStyle {
		case "dark":
			canvasBg = tc.CodeBackground
		case "light":
			canvasBg = tc.SurfaceOverlay
		case "grid":
			canvasBg = tc.Canvas
		}

		if ci.loading {
			// Background decode still in flight (see getImage).
			ui.Column(c).Grow(1).Center().Gap(10).Padding(24).Children(func() {
				ui.Spinner(c).Size(18, 18).Label("Loading image…")
			})
			return
		}

		if ci.err != nil || ci.src == nil {
			// Error state
			ui.Column(c).Grow(1).Center().Gap(14).Padding(24).Children(func() {
				ui.Box(c).Size(56, 56).Radius(12).Background(tc.Error.Alpha(0.12)).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, icons.TablerAlertTriangle).Width(28).Height(28).TextColor(tc.Error)
				})
				ui.Column(c).AlignItems(ui.Center).Gap(4).Children(func() {
					ui.Text(c, filepath.Base(relPath)).FontSize(14).FontWeight(600)
					if ci.err != nil {
						ui.Text(c, fmt.Sprintf("Failed to load image: %v", ci.err)).FontSize(12).TextColor(tc.Error)
					}
					ui.Text(c, fullPath).FontSize(11).TextColor(tc.TextMuted.Alpha(0.7)).MaxWidth(380).SingleLine()
				})
				ui.Row(c).Gap(10).Children(func() {
					cta := ui.PrimaryButton(c, "Open with System Viewer").FontSize(12)
					if cta.Clicked() {
						_ = mygo.Shell.OpenPath(fullPath)
					}
					rf := ui.Button(c, "Reveal in Finder").FontSize(12)
					if rf.Clicked() {
						mygo.Shell.ShowItemInFolder(fullPath)
					}
				})
			})
			return
		}

		// Centered Canvas: Fit mode fills the available viewport; zoomed mode scrolls both axes.
		if fitMode {
			ui.Column(c.Key("img-fit-canvas-" + fullPath)).Grow(1).FillWidth().FillHeight().Center().Padding(16).Background(canvasBg).Children(func() {
				ui.Image(c, ci.src).Fit(ui.Contain).Grow(1).FillWidth().FillHeight()
			})
		} else {
			ui.ScrollBoth(c).Grow(1).FillWidth().Background(canvasBg).Children(func() {
				centerBox := ui.Column(c).Grow(1).FillWidth().Center().Padding(28)
				centerBox.Children(func() {
					// Outer card around image to give distinct shadow and border
					imgCard := ui.Column(c.Key("img-card-"+fullPath)).Radius(6).Clip().
						BorderWidth(1).BorderColor(tc.Border.Alpha(0.3)).
						Shadow(0, 10, 32, -4, ui.RGBA(0, 0, 0, 0.45))

					// Give the card a tone related to the chosen backdrop.
					if bgStyle == "grid" {
						imgCard.Background(tc.SurfaceRaised)
					} else if bgStyle == "light" {
						imgCard.Background(tc.SurfaceOverlay)
					} else {
						imgCard.Background(tc.CodeBackground)
					}

					imgCard.Children(func() {
						if ci.width > 0 && ci.height > 0 {
							targetW := float32(ci.width) * zoom
							targetH := float32(ci.height) * zoom
							ui.Image(c, ci.src).Size(targetW, targetH)
						} else {
							ui.Image(c, ci.src).Fit(ui.Contain).Grow(1).FillWidth().FillHeight()
						}
					})
				})
			})
		}

		// 3. Footer Status Bar
		ui.Row(c).Height(24).Padding(0, 12).Gap(8).AlignItems(ui.Center).
			BorderWidth(1, 0, 0, 0).BorderColor(tc.Border).Children(func() {
			ui.Text(c, relPath).FontSize(10).TextColor(tc.TextMuted).SingleLine()
			ui.Box(c).Grow(1)
			if ci.width > 0 && ci.height > 0 {
				ui.Text(c, fmt.Sprintf("%d × %d px", ci.width, ci.height)).FontSize(10).TextColor(tc.TextMuted)
			}
			zoomText := fmt.Sprintf("%.0f%%", zoom*100)
			if fitMode {
				zoomText = "Fit"
			}
			ui.Text(c, "Zoom: "+zoomText).FontSize(10).TextColor(tc.TextMuted)
		})
	})
}
