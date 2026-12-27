package paint

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
)

// NewCanvas creates a new layered raster canvas of the given dimensions.
func NewCanvas(width, height int, bg color.NRGBA) *Canvas {
	if width <= 0 {
		width = 1024
	}
	if height <= 0 {
		height = 1024
	}
	if bg.A == 0 {
		bg = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	}
	c := &Canvas{
		Width:   width,
		Height:  height,
		BgColor: bg,
		Version: 1,
	}
	c.addLayerLocked("Layer 1", BlendNormal, 1.0, false)
	return c
}

func (c *Canvas) addLayerLocked(name string, mode BlendMode, opacity float64, clip bool) *Layer {
	c.nextLayerSeq++
	id := fmt.Sprintf("layer-%d", c.nextLayerSeq)
	if name == "" {
		name = fmt.Sprintf("Layer %d", c.nextLayerSeq)
	}
	if mode == "" {
		mode = BlendNormal
	}
	if opacity <= 0 || opacity > 1 {
		opacity = 1.0
	}
	l := &Layer{
		ID:          id,
		Name:        name,
		Visible:     true,
		Opacity:     opacity,
		BlendMode:   mode,
		ClipToBelow: clip,
		Image:       image.NewNRGBA(image.Rect(0, 0, c.Width, c.Height)),
	}
	c.Layers = append(c.Layers, l)
	c.ActiveLayerID = l.ID
	c.Version++
	return l
}

// AddLayer creates a new layer on top of the stack (or above active) and selects it.
func (c *Canvas) AddLayer(name string, mode BlendMode, opacity float64, clipToBelow bool) LayerInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.addLayerLocked(name, mode, opacity, clipToBelow)
	return layerToInfo(l, c.ActiveLayerID)
}

// SelectLayer sets the active layer by ID or name.
func (c *Canvas) SelectLayer(idOrName string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	idx := c.findLayerIdxLocked(idOrName)
	if idx < 0 {
		return fmt.Errorf("layer %q not found", idOrName)
	}
	c.ActiveLayerID = c.Layers[idx].ID
	return nil
}

// DeleteLayer removes a layer by ID/name (refuses if it is the only layer).
func (c *Canvas) DeleteLayer(idOrName string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.Layers) <= 1 {
		return fmt.Errorf("cannot delete the only remaining layer")
	}
	idx := c.findLayerIdxLocked(idOrName)
	if idx < 0 {
		return fmt.Errorf("layer %q not found", idOrName)
	}
	deletedID := c.Layers[idx].ID
	wasActive := deletedID == c.ActiveLayerID
	copy(c.Layers[idx:], c.Layers[idx+1:])
	c.Layers[len(c.Layers)-1] = nil
	c.Layers = c.Layers[:len(c.Layers)-1]
	c.pruneUndoForLayerLocked(deletedID)
	if wasActive {
		newIdx := idx
		if newIdx >= len(c.Layers) {
			newIdx = len(c.Layers) - 1
		}
		c.ActiveLayerID = c.Layers[newIdx].ID
	}
	c.Version++
	return nil
}

// SetLayerProps updates visibility, opacity, blend mode, or clipping of a layer.
func (c *Canvas) SetLayerProps(idOrName string, visible *bool, opacity *float64, mode *BlendMode, clip *bool, name *string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	idx := c.findLayerIdxLocked(idOrName)
	if idx < 0 {
		return fmt.Errorf("layer %q not found", idOrName)
	}
	l := c.Layers[idx]
	if visible != nil {
		l.Visible = *visible
	}
	if opacity != nil {
		op := *opacity
		if op < 0 {
			op = 0
		} else if op > 1 {
			op = 1
		}
		l.Opacity = op
	}
	if mode != nil && *mode != "" {
		l.BlendMode = *mode
	}
	if clip != nil {
		l.ClipToBelow = *clip
	}
	if name != nil && *name != "" {
		l.Name = *name
	}
	c.Version++
	return nil
}

// MoveLayer moves a layer up (+1) or down (-1) in the stack.
func (c *Canvas) MoveLayer(idOrName string, delta int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	idx := c.findLayerIdxLocked(idOrName)
	if idx < 0 {
		return fmt.Errorf("layer %q not found", idOrName)
	}
	target := idx + delta
	if target < 0 || target >= len(c.Layers) {
		return nil
	}
	c.Layers[idx], c.Layers[target] = c.Layers[target], c.Layers[idx]
	c.Version++
	return nil
}

// SetLayerLocked toggles edit protection on a layer (blocks both manual & AI edits).
func (c *Canvas) SetLayerLocked(idOrName string, locked bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	idx := c.findLayerIdxLocked(idOrName)
	if idx < 0 {
		return fmt.Errorf("layer %q not found", idOrName)
	}
	c.Layers[idx].Locked = locked
	c.Version++
	return nil
}

// HasLockedLayers returns true if any layer is currently locked.
func (c *Canvas) HasLockedLayers() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, l := range c.Layers {
		if l.Locked {
			return true
		}
	}
	return false
}

// LockedLayerIDs returns IDs of all locked layers.
func (c *Canvas) LockedLayerIDs() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var ids []string
	for _, l := range c.Layers {
		if l.Locked {
			ids = append(ids, l.ID)
		}
	}
	return ids
}

// IsLayerLocked reports whether the specified (or active) layer is locked.
func (c *Canvas) IsLayerLocked(idOrName string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	l := c.resolveLayerLocked(idOrName)
	return l != nil && l.Locked
}

// BeginBatchUndo starts grouping subsequent mutations on each layer into a
// single undo step (used so an entire AI paint turn reverts with one ⌘Z).
func (c *Canvas) BeginBatchUndo() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.batchActive = true
	c.batchSaved = map[string]bool{}
}

// EndBatchUndo ends batch undo grouping.
func (c *Canvas) EndBatchUndo() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.batchActive = false
	c.batchSaved = nil
}

// DuplicateLayer duplicates the specified (or active) layer above itself.
func (c *Canvas) DuplicateLayer(idOrName string) (LayerInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	src := c.resolveLayerLocked(idOrName)
	if src == nil {
		return LayerInfo{}, fmt.Errorf("layer %q not found", idOrName)
	}
	c.nextLayerSeq++
	dup := &Layer{
		ID:          fmt.Sprintf("layer-%d", c.nextLayerSeq),
		Name:        src.Name + " Copy",
		Visible:     src.Visible,
		Locked:      false,
		Opacity:     src.Opacity,
		BlendMode:   src.BlendMode,
		ClipToBelow: src.ClipToBelow,
		Image:       cloneNRGBA(src.Image),
	}
	idx := c.findLayerIdxLocked(src.ID)
	c.Layers = append(c.Layers, nil)
	copy(c.Layers[idx+2:], c.Layers[idx+1:])
	c.Layers[idx+1] = dup
	c.ActiveLayerID = dup.ID
	c.Version++
	return layerToInfo(dup, c.ActiveLayerID), nil
}

// MergeDown flattens the specified (or active) layer into the layer directly below it.
func (c *Canvas) MergeDown(idOrName string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.resolveLayerLocked(idOrName)
	if l == nil {
		return fmt.Errorf("layer %q not found", idOrName)
	}
	idx := c.findLayerIdxLocked(l.ID)
	if idx <= 0 {
		return fmt.Errorf("no layer below to merge into")
	}
	below := c.Layers[idx-1]
	if below.Locked || l.Locked {
		return fmt.Errorf("cannot merge locked layer")
	}
	c.pushUndoLocked(below)
	blendLayer(below.Image, l.Image, below.Image, l.ClipToBelow, l.Opacity, l.BlendMode)
	mergedID := l.ID
	copy(c.Layers[idx:], c.Layers[idx+1:])
	c.Layers[len(c.Layers)-1] = nil
	c.Layers = c.Layers[:len(c.Layers)-1]
	c.pruneUndoForLayerLocked(mergedID)
	c.ActiveLayerID = below.ID
	c.Version++
	return nil
}

// RenderLayerThumbnail renders a nearest-neighbor downscaled thumbnail of layerID.
func (c *Canvas) RenderLayerThumbnail(idOrName string, size int) *image.NRGBA {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if size <= 0 {
		size = 36
	}
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	l := c.resolveLayerLocked(idOrName)
	if l == nil || l.Image == nil {
		return out
	}
	sw, sh := l.Image.Bounds().Dx(), l.Image.Bounds().Dy()
	if sw <= 0 || sh <= 0 {
		return out
	}
	for y := 0; y < size; y++ {
		sy := y * sh / size
		for x := 0; x < size; x++ {
			sx := x * sw / size
			offS := l.Image.PixOffset(sx, sy)
			offD := out.PixOffset(x, y)
			out.Pix[offD] = l.Image.Pix[offS]
			out.Pix[offD+1] = l.Image.Pix[offS+1]
			out.Pix[offD+2] = l.Image.Pix[offS+2]
			out.Pix[offD+3] = l.Image.Pix[offS+3]
		}
	}
	return out
}

// ResetWithLayers replaces the canvas dimensions and full layer stack atomically
// (used when opening a Studio v2 Paint artifact bundle from Vault).
func (c *Canvas) ResetWithLayers(width, height int, bg color.NRGBA, layers []*Layer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if width <= 0 {
		width = 1024
	}
	if height <= 0 {
		height = 1024
	}
	if bg.A == 0 {
		bg = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	}
	c.Width = width
	c.Height = height
	c.BgColor = bg
	c.Layers = layers
	c.undoStack = nil
	c.redoStack = nil
	c.batchActive = false
	c.batchSaved = nil
	c.nextLayerSeq = len(layers)
	if len(layers) > 0 {
		c.ActiveLayerID = layers[len(layers)-1].ID
	} else {
		c.addLayerLocked("Layer 1", BlendNormal, 1.0, false)
	}
	c.Version++
}

// EncodeLayerPNG encodes a single layer's bitmap to PNG bytes.
func (c *Canvas) EncodeLayerPNG(idOrName string) ([]byte, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	l := c.resolveLayerLocked(idOrName)
	if l == nil || l.Image == nil {
		return nil, fmt.Errorf("layer %q not found", idOrName)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, l.Image); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// DecodeNRGBA decodes PNG bytes into an *image.NRGBA matching target dimensions.
func DecodeNRGBA(raw []byte) (*image.NRGBA, error) {
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst, nil
}

// ClearLayer clears all pixels on the specified (or active) layer.
func (c *Canvas) ClearLayer(idOrName string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.resolveLayerLocked(idOrName)
	if l == nil {
		return fmt.Errorf("no active layer")
	}
	if l.Locked {
		return fmt.Errorf("layer %q is locked", l.Name)
	}
	c.pushUndoLocked(l)
	clear(l.Image.Pix)
	c.Version++
	return nil
}

// ListLayers returns a snapshot of all layers from bottom to top.
func (c *Canvas) ListLayers() []LayerInfo {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]LayerInfo, len(c.Layers))
	for i, l := range c.Layers {
		out[i] = layerToInfo(l, c.ActiveLayerID)
	}
	return out
}

// GetVersion returns the current mutation counter.
func (c *Canvas) GetVersion() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.Version
}

// Undo restores the previous pixel state of the modified layer.
func (c *Canvas) Undo() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(c.undoStack) > 0 {
		last := len(c.undoStack) - 1
		snap := c.undoStack[last]
		c.undoStack[last] = undoSnapshot{}
		c.undoStack = c.undoStack[:last]
		idx := c.findLayerIdxLocked(snap.layerID)
		if idx < 0 {
			continue
		}
		l := c.Layers[idx]
		cloned := cloneNRGBA(l.Image)
		c.redoStack = appendUndoSnapshot(c.redoStack, undoSnapshot{
			layerID: l.ID,
			img:     cloned,
			bytes:   len(cloned.Pix),
		})
		l.Image = snap.img
		c.Version++
		return true
	}
	return false
}

// Redo re-applies the undone pixel state.
func (c *Canvas) Redo() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(c.redoStack) > 0 {
		last := len(c.redoStack) - 1
		snap := c.redoStack[last]
		c.redoStack[last] = undoSnapshot{}
		c.redoStack = c.redoStack[:last]
		idx := c.findLayerIdxLocked(snap.layerID)
		if idx < 0 {
			continue
		}
		l := c.Layers[idx]
		cloned := cloneNRGBA(l.Image)
		c.undoStack = appendUndoSnapshot(c.undoStack, undoSnapshot{
			layerID: l.ID,
			img:     cloned,
			bytes:   len(cloned.Pix),
		})
		l.Image = snap.img
		c.Version++
		return true
	}
	return false
}

func (c *Canvas) pushUndoLocked(l *Layer) {
	if c.batchActive {
		if c.batchSaved == nil {
			c.batchSaved = map[string]bool{}
		}
		if c.batchSaved[l.ID] {
			return
		}
		c.batchSaved[l.ID] = true
	}
	cloned := cloneNRGBA(l.Image)
	c.undoStack = appendUndoSnapshot(c.undoStack, undoSnapshot{
		layerID: l.ID,
		img:     cloned,
		bytes:   len(cloned.Pix),
	})
	clear(c.redoStack)
	c.redoStack = nil
}

func appendUndoSnapshot(stack []undoSnapshot, snap undoSnapshot) []undoSnapshot {
	stack = append(stack, snap)
	totalBytes := 0
	for _, s := range stack {
		totalBytes += s.bytes
	}
	drop := 0
	for len(stack)-drop > maxUndoEntries || (len(stack)-drop > 1 && totalBytes > maxUndoBytes) {
		totalBytes -= stack[drop].bytes
		drop++
	}
	if drop > 0 {
		for i := 0; i < drop; i++ {
			stack[i] = undoSnapshot{}
		}
		n := copy(stack, stack[drop:])
		for i := n; i < len(stack); i++ {
			stack[i] = undoSnapshot{}
		}
		stack = stack[:n]
	}
	return stack
}

func (c *Canvas) pruneUndoForLayerLocked(layerID string) {
	filter := func(stack []undoSnapshot) []undoSnapshot {
		out := stack[:0]
		for _, s := range stack {
			if s.layerID != layerID {
				out = append(out, s)
			}
		}
		for i := len(out); i < len(stack); i++ {
			stack[i] = undoSnapshot{}
		}
		return out
	}
	c.undoStack = filter(c.undoStack)
	c.redoStack = filter(c.redoStack)
}

func (c *Canvas) findLayerIdxLocked(idOrName string) int {
	for i, l := range c.Layers {
		if l.ID == idOrName || l.Name == idOrName {
			return i
		}
	}
	return -1
}

func (c *Canvas) resolveLayerLocked(idOrName string) *Layer {
	if idOrName != "" {
		if idx := c.findLayerIdxLocked(idOrName); idx >= 0 {
			return c.Layers[idx]
		}
		return nil
	}
	if idx := c.findLayerIdxLocked(c.ActiveLayerID); idx >= 0 {
		return c.Layers[idx]
	}
	if len(c.Layers) > 0 {
		return c.Layers[len(c.Layers)-1]
	}
	return nil
}

func layerToInfo(l *Layer, activeID string) LayerInfo {
	return LayerInfo{
		ID:          l.ID,
		Name:        l.Name,
		Visible:     l.Visible,
		Locked:      l.Locked,
		Opacity:     l.Opacity,
		BlendMode:   l.BlendMode,
		ClipToBelow: l.ClipToBelow,
		Active:      l.ID == activeID,
	}
}

func cloneNRGBA(src *image.NRGBA) *image.NRGBA {
	dst := image.NewNRGBA(src.Rect)
	copy(dst.Pix, src.Pix)
	return dst
}

// Composite flattens all visible layers into a single NRGBA image (preserving alpha).
func (c *Canvas) Composite() *image.NRGBA {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.compositeLocked(nil)
}

// CompositeWithBg flattens all visible layers onto a solid background color.
func (c *Canvas) CompositeWithBg(bg color.NRGBA) *image.NRGBA {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.compositeLocked(&bg)
}

func (c *Canvas) compositeLocked(bg *color.NRGBA) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, c.Width, c.Height))
	if bg != nil && bg.A > 0 {
		for i := 0; i < len(out.Pix); i += 4 {
			out.Pix[i] = bg.R
			out.Pix[i+1] = bg.G
			out.Pix[i+2] = bg.B
			out.Pix[i+3] = bg.A
		}
	}

	var clipBase *image.NRGBA
	for _, l := range c.Layers {
		if !l.Visible || l.Opacity <= 0 || l.Image == nil {
			if !l.ClipToBelow {
				clipBase = nil
			}
			continue
		}
		if !l.ClipToBelow {
			clipBase = l.Image
		}
		blendLayer(out, l.Image, clipBase, l.ClipToBelow, l.Opacity, l.BlendMode)
	}
	return out
}

func blendLayer(dst, src, clipBase *image.NRGBA, clip bool, opacity float64, mode BlendMode) {
	pixLen := len(dst.Pix)
	if len(src.Pix) < pixLen {
		pixLen = len(src.Pix)
	}
	if clip && clipBase != nil && len(clipBase.Pix) < pixLen {
		pixLen = len(clipBase.Pix)
	}
	for i := 0; i < pixLen; i += 4 {
		sa := float64(src.Pix[i+3]) / 255.0 * opacity
		if clip && clipBase != nil {
			sa *= float64(clipBase.Pix[i+3]) / 255.0
		}
		if sa <= 0.0005 {
			continue
		}

		sr := float64(src.Pix[i]) / 255.0
		sg := float64(src.Pix[i+1]) / 255.0
		sb := float64(src.Pix[i+2]) / 255.0

		da := float64(dst.Pix[i+3]) / 255.0
		dr := float64(dst.Pix[i]) / 255.0
		dg := float64(dst.Pix[i+1]) / 255.0
		db := float64(dst.Pix[i+2]) / 255.0

		var br, bg, bb float64
		if da > 0 {
			br = blendChannel(dr, sr, mode)
			bg = blendChannel(dg, sg, mode)
			bb = blendChannel(db, sb, mode)
		} else {
			br, bg, bb = sr, sg, sb
		}

		// Porter-Duff Source-Over with blended color where both overlap
		outA := sa + da*(1-sa)
		if outA <= 0 {
			continue
		}
		// Color blend: (sa*(1-da)*S + sa*da*B + da*(1-sa)*D) / outA
		outR := (sa*(1-da)*sr + sa*da*br + da*(1-sa)*dr) / outA
		outG := (sa*(1-da)*sg + sa*da*bg + da*(1-sa)*dg) / outA
		outB := (sa*(1-da)*sb + sa*da*bb + da*(1-sa)*db) / outA

		dst.Pix[i] = clampU8(outR * 255.0)
		dst.Pix[i+1] = clampU8(outG * 255.0)
		dst.Pix[i+2] = clampU8(outB * 255.0)
		dst.Pix[i+3] = clampU8(outA * 255.0)
	}
}

func blendChannel(d, s float64, mode BlendMode) float64 {
	switch mode {
	case BlendMultiply:
		return d * s
	case BlendScreen:
		return 1 - (1-d)*(1-s)
	case BlendOverlay:
		if d < 0.5 {
			return 2 * d * s
		}
		return 1 - 2*(1-d)*(1-s)
	case BlendAdd:
		v := d + s
		if v > 1 {
			return 1
		}
		return v
	default:
		return s
	}
}

func clampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// ExportPNG writes the composited canvas (with alpha transparency) to a PNG file.
func (c *Canvas) ExportPNG(destPath string) error {
	if destPath == "" {
		return fmt.Errorf("destination path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return err
	}
	img := c.Composite()
	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// ExportJPEG writes the composited canvas flattened onto bg (default white) to a JPEG file.
func (c *Canvas) ExportJPEG(destPath string, quality int, bg color.NRGBA) error {
	if destPath == "" {
		return fmt.Errorf("destination path is empty")
	}
	if quality <= 0 || quality > 100 {
		quality = 92
	}
	if bg.A == 0 {
		bg = c.BgColor
	}
	if bg.A == 0 {
		bg = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return err
	}
	img := c.CompositeWithBg(bg)
	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer f.Close()
	return jpeg.Encode(f, img, &jpeg.Options{Quality: quality})
}

// SnapshotPNGBase64 encodes the composited canvas (or optional crop region) over white as base64 PNG.
func (c *Canvas) SnapshotPNGBase64(region *image.Rectangle) (string, int, int, error) {
	return c.SnapshotPNGBase64WithGrid(region, false)
}

// SnapshotPNGBase64WithGrid encodes the composited canvas (or optional crop region) as base64 PNG,
// optionally overlaying a 128px coordinate grid with pixel labels for AI spatial accuracy.
func (c *Canvas) SnapshotPNGBase64WithGrid(region *image.Rectangle, showGrid bool) (string, int, int, error) {
	img := c.CompositeWithBg(c.BgColor)
	if showGrid {
		drawCoordGrid(img, 128)
	}
	var target image.Image = img
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if region != nil {
		r := region.Intersect(img.Bounds())
		if !r.Empty() {
			target = img.SubImage(r)
			w, h = r.Dx(), r.Dy()
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, target); err != nil {
		return "", 0, 0, err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), w, h, nil
}

func drawCoordGrid(img *image.NRGBA, step int) {
	if step <= 0 {
		step = 128
	}
	b := img.Bounds()
	lineCol := color.NRGBA{R: 70, G: 130, B: 220, A: 95}
	centerCol := color.NRGBA{R: 220, G: 70, B: 110, A: 115}
	labelCol := color.NRGBA{R: 40, G: 90, B: 170, A: 210}

	blendPx := func(x, y int, col color.NRGBA) {
		if x < b.Min.X || x >= b.Max.X || y < b.Min.Y || y >= b.Max.Y {
			return
		}
		off := img.PixOffset(x, y)
		sa := float64(col.A) / 255.0
		inv := 1.0 - sa
		img.Pix[off] = clampU8(float64(col.R)*sa + float64(img.Pix[off])*inv)
		img.Pix[off+1] = clampU8(float64(col.G)*sa + float64(img.Pix[off+1])*inv)
		img.Pix[off+2] = clampU8(float64(col.B)*sa + float64(img.Pix[off+2])*inv)
		img.Pix[off+3] = 255
	}

	cx := b.Min.X + b.Dx()/2
	for x := b.Min.X; x < b.Max.X; x += step {
		for y := b.Min.Y; y < b.Max.Y; y++ {
			blendPx(x, y, lineCol)
		}
		if x > b.Min.X {
			drawMiniNumber(blendPx, x+4, b.Min.Y+4, x, labelCol)
		}
	}
	// Highlight vertical center axis for symmetry reference
	for y := b.Min.Y; y < b.Max.Y; y++ {
		blendPx(cx, y, centerCol)
	}
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x++ {
			blendPx(x, y, lineCol)
		}
		if y > b.Min.Y {
			drawMiniNumber(blendPx, b.Min.X+4, y+4, y, labelCol)
		}
	}
}

var miniDigits = [10][5]uint8{
	{0b111, 0b101, 0b101, 0b101, 0b111}, // 0
	{0b010, 0b110, 0b010, 0b010, 0b111}, // 1
	{0b111, 0b001, 0b111, 0b100, 0b111}, // 2
	{0b111, 0b001, 0b111, 0b001, 0b111}, // 3
	{0b101, 0b101, 0b111, 0b001, 0b001}, // 4
	{0b111, 0b100, 0b111, 0b001, 0b111}, // 5
	{0b111, 0b100, 0b111, 0b101, 0b111}, // 6
	{0b111, 0b001, 0b001, 0b010, 0b010}, // 7
	{0b111, 0b101, 0b111, 0b101, 0b111}, // 8
	{0b111, 0b101, 0b111, 0b001, 0b111}, // 9
}

func drawMiniNumber(put func(int, int, color.NRGBA), x, y, val int, col color.NRGBA) {
	s := fmt.Sprintf("%d", val)
	const scale = 2
	curX := x
	for i := 0; i < len(s); i++ {
		d := int(s[i] - '0')
		if d < 0 || d > 9 {
			continue
		}
		glyph := miniDigits[d]
		for row := 0; row < 5; row++ {
			for bit := 0; bit < 3; bit++ {
				if (glyph[row]>>(2-bit))&1 == 1 {
					for sy := 0; sy < scale; sy++ {
						for sx := 0; sx < scale; sx++ {
							put(curX+bit*scale+sx, y+row*scale+sy, col)
						}
					}
				}
			}
		}
		curX += 4 * scale
	}
}
