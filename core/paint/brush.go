package paint

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
)

// ParseHexColor parses #RGB, #RRGGBB, or #RRGGBBAA into color.NRGBA.
func ParseHexColor(hex string) (color.NRGBA, error) {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	switch len(s) {
	case 3:
		r, err1 := strconv.ParseUint(strings.Repeat(s[0:1], 2), 16, 8)
		g, err2 := strconv.ParseUint(strings.Repeat(s[1:2], 2), 16, 8)
		b, err3 := strconv.ParseUint(strings.Repeat(s[2:3], 2), 16, 8)
		if err1 != nil || err2 != nil || err3 != nil {
			return color.NRGBA{}, fmt.Errorf("invalid hex color %q", hex)
		}
		return color.NRGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}, nil
	case 6:
		v, err := strconv.ParseUint(s, 16, 32)
		if err != nil {
			return color.NRGBA{}, fmt.Errorf("invalid hex color %q", hex)
		}
		return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}, nil
	case 8:
		v, err := strconv.ParseUint(s, 16, 32)
		if err != nil {
			return color.NRGBA{}, fmt.Errorf("invalid hex color %q", hex)
		}
		return color.NRGBA{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: uint8(v)}, nil
	default:
		return color.NRGBA{}, fmt.Errorf("invalid hex color %q", hex)
	}
}

// DrawStroke renders a smooth anti-aliased brush stroke onto the active layer.
func (c *Canvas) DrawStroke(opts StrokeOpts, points []Point) error {
	if len(points) == 0 {
		return fmt.Errorf("stroke requires at least 1 point")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.resolveLayerLocked("")
	if l == nil {
		return fmt.Errorf("no active layer")
	}
	if l.Locked {
		return fmt.Errorf("layer %q is locked", l.Name)
	}
	c.pushUndoLocked(l)

	c.drawStrokeOnLayerLocked(l.Image, opts, points)
	if opts.SymmetryX || c.SymmetryX {
		mirrored := make([]Point, len(points))
		for i, p := range points {
			mirrored[i] = Point{X: float64(c.Width) - p.X, Y: p.Y, Pressure: p.Pressure}
		}
		c.drawStrokeOnLayerLocked(l.Image, opts, mirrored)
	}
	c.Version++
	return nil
}

// DrawStrokeNoUndo renders a stroke onto the active layer without pushing an undo snapshot
// (used for interactive live mouse drag; caller pushes undo once on mouse down).
func (c *Canvas) PushUndo() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if l := c.resolveLayerLocked(""); l != nil {
		c.pushUndoLocked(l)
	}
}

// DrawStrokeSegment renders a stroke segment onto the active layer without pushing undo.
func (c *Canvas) DrawStrokeSegment(opts StrokeOpts, points []Point) {
	if len(points) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.resolveLayerLocked("")
	if l == nil || l.Locked {
		return
	}
	c.drawStrokeOnLayerLocked(l.Image, opts, points)
	if opts.SymmetryX || c.SymmetryX {
		mirrored := make([]Point, len(points))
		for i, p := range points {
			mirrored[i] = Point{X: float64(c.Width) - p.X, Y: p.Y, Pressure: p.Pressure}
		}
		c.drawStrokeOnLayerLocked(l.Image, opts, mirrored)
	}
	c.Version++
}

func (c *Canvas) drawStrokeOnLayerLocked(img *image.NRGBA, opts StrokeOpts, points []Point) {
	if opts.Size <= 0 {
		opts.Size = 4
	}
	if opts.Opacity <= 0 || opts.Opacity > 1 {
		opts.Opacity = 1.0
	}
	if opts.Brush == "" {
		opts.Brush = BrushInk
	}
	hardness := opts.Hardness
	if hardness <= 0 {
		switch opts.Brush {
		case BrushInk:
			hardness = 0.92
		case BrushPencil:
			hardness = 0.72
		case BrushAirbrush:
			hardness = 0.12
		case BrushWatercolor:
			hardness = 0.35
		case BrushFlat:
			hardness = 0.55
		case BrushSmudge:
			hardness = 0.25
		case BrushEraser:
			hardness = 0.85
		default:
			hardness = 0.85
		}
	}

	samples := sampleCatmullRom(points, 12)
	if len(samples) == 0 {
		return
	}

	// Compute cumulative arc length for tapering
	cumLen := make([]float64, len(samples))
	totalLen := 0.0
	for i := 1; i < len(samples); i++ {
		dx := samples[i].X - samples[i-1].X
		dy := samples[i].Y - samples[i-1].Y
		totalLen += math.Hypot(dx, dy)
		cumLen[i] = totalLen
	}

	dabSpacing := math.Max(0.45, opts.Size*0.18)
	if opts.Brush == BrushAirbrush {
		dabSpacing = math.Max(1.0, opts.Size*0.22)
	} else if opts.Brush == BrushFlat || opts.Brush == BrushSmudge {
		dabSpacing = math.Max(0.8, opts.Size*0.15)
	}

	var smudgeCarry color.NRGBA
	smudgeInit := false

	stampAt := func(p Point, distFrac, angle float64) {
		press := p.Pressure
		if press <= 0 {
			press = 1.0
			if opts.TaperIn > 0 && distFrac < opts.TaperIn {
				press = math.Min(press, math.Max(0.12, distFrac/opts.TaperIn))
			}
			if opts.TaperOut > 0 && distFrac > 1.0-opts.TaperOut {
				press = math.Min(press, math.Max(0.12, (1.0-distFrac)/opts.TaperOut))
			}
		}
		radius := math.Max(0.5, (opts.Size*0.5)*press)
		alpha := opts.Opacity * (float64(opts.Color.A) / 255.0)
		switch opts.Brush {
		case BrushPencil:
			alpha *= 0.85
		case BrushAirbrush:
			alpha *= 0.22
		case BrushWatercolor:
			alpha *= 0.35
		case BrushFlat:
			alpha *= 0.42
			stampFlatDab(img, p.X, p.Y, radius, angle, opts.Color, alpha, hardness)
			return
		case BrushSmudge:
			if !smudgeInit {
				smudgeCarry = sampleAvgColor(img, p.X, p.Y, radius*0.6)
				smudgeInit = true
			}
			smudgeCarry = stampSmudgeDab(img, p.X, p.Y, radius, smudgeCarry, opts.Opacity, hardness)
			return
		}
		stampDab(img, p.X, p.Y, radius, opts.Color, alpha, hardness, opts.Brush == BrushEraser, opts.Brush == BrushPencil)
	}

	if totalLen < 0.001 {
		stampAt(samples[0], 0.5, 0)
		return
	}

	nextDist := 0.0
	lastAng := 0.0
	for i := 1; i < len(samples); i++ {
		segStart := cumLen[i-1]
		segEnd := cumLen[i]
		segLen := segEnd - segStart
		if segLen <= 0.0001 {
			continue
		}
		lastAng = math.Atan2(samples[i].Y-samples[i-1].Y, samples[i].X-samples[i-1].X)
		for nextDist <= segEnd {
			u := (nextDist - segStart) / segLen
			px := samples[i-1].X + u*(samples[i].X-samples[i-1].X)
			py := samples[i-1].Y + u*(samples[i].Y-samples[i-1].Y)
			pr := samples[i-1].Pressure + u*(samples[i].Pressure-samples[i-1].Pressure)
			stampAt(Point{X: px, Y: py, Pressure: pr}, nextDist/totalLen, lastAng)
			nextDist += dabSpacing
		}
	}
	stampAt(samples[len(samples)-1], 1.0, lastAng)
}

func stampDab(img *image.NRGBA, cx, cy, radius float64, col color.NRGBA, alpha, hardness float64, erase, pencil bool) {
	b := img.Bounds()
	minX := int(math.Floor(cx - radius - 1))
	maxX := int(math.Ceil(cx + radius + 1))
	minY := int(math.Floor(cy - radius - 1))
	maxY := int(math.Ceil(cy + radius + 1))
	if minX < b.Min.X {
		minX = b.Min.X
	}
	if maxX > b.Max.X-1 {
		maxX = b.Max.X - 1
	}
	if minY < b.Min.Y {
		minY = b.Min.Y
	}
	if maxY > b.Max.Y-1 {
		maxY = b.Max.Y - 1
	}
	if minX > maxX || minY > maxY {
		return
	}

	sr := float64(col.R)
	sg := float64(col.G)
	sb := float64(col.B)

	for y := minY; y <= maxY; y++ {
		dy := float64(y) + 0.5 - cy
		for x := minX; x <= maxX; x++ {
			dx := float64(x) + 0.5 - cx
			d := math.Hypot(dx, dy) / radius
			if d >= 1.0 {
				continue
			}
			var falloff float64
			if d <= hardness {
				falloff = 1.0
			} else {
				t := (d - hardness) / math.Max(0.001, 1.0-hardness)
				// Smoothstep falloff
				falloff = 1.0 - t*t*(3.0-2.0*t)
			}
			if pencil {
				// Subtle deterministic paper grain
				grain := 0.78 + 0.22*math.Sin(float64(x)*1.7+float64(y)*2.3)
				falloff *= grain
			}
			sa := alpha * falloff
			if sa <= 0.001 {
				continue
			}

			off := img.PixOffset(x, y)
			if erase {
				da := float64(img.Pix[off+3]) / 255.0
				na := da * (1.0 - sa)
				img.Pix[off+3] = clampU8(na * 255.0)
				continue
			}

			da := float64(img.Pix[off+3]) / 255.0
			outA := sa + da*(1.0-sa)
			if outA <= 0.0001 {
				continue
			}
			dr := float64(img.Pix[off])
			dg := float64(img.Pix[off+1])
			db := float64(img.Pix[off+2])

			img.Pix[off] = clampU8((sr*sa + dr*da*(1.0-sa)) / outA)
			img.Pix[off+1] = clampU8((sg*sa + dg*da*(1.0-sa)) / outA)
			img.Pix[off+2] = clampU8((sb*sa + db*da*(1.0-sa)) / outA)
			img.Pix[off+3] = clampU8(outA * 255.0)
		}
	}
}

// DrawBezierFill fills a smooth closed Catmull-Rom shape on the active layer with 2x2 AA.
func (c *Canvas) DrawBezierFill(points []Point, fillColor color.NRGBA, symmetryX bool) error {
	if len(points) < 3 {
		return fmt.Errorf("bezier fill requires at least 3 points")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.resolveLayerLocked("")
	if l == nil {
		return fmt.Errorf("no active layer")
	}
	if l.Locked {
		return fmt.Errorf("layer %q is locked", l.Name)
	}
	c.pushUndoLocked(l)

	c.fillClosedSplineLocked(l.Image, points, fillColor)
	if symmetryX || c.SymmetryX {
		mirrored := make([]Point, len(points))
		for i, p := range points {
			mirrored[i] = Point{X: float64(c.Width) - p.X, Y: p.Y}
		}
		c.fillClosedSplineLocked(l.Image, mirrored, fillColor)
	}
	c.Version++
	return nil
}

func (c *Canvas) fillClosedSplineLocked(img *image.NRGBA, points []Point, col color.NRGBA) {
	closed := make([]Point, len(points)+1)
	copy(closed, points)
	closed[len(points)] = points[0]
	poly := sampleCatmullRomClosed(points, 10)
	if len(poly) < 3 {
		return
	}

	minX, maxX := poly[0].X, poly[0].X
	minY, maxY := poly[0].Y, poly[0].Y
	for _, p := range poly[1:] {
		if p.X < minX {
			minX = p.X
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}

	b := img.Bounds()
	x0 := max(b.Min.X, int(math.Floor(minX)))
	x1 := min(b.Max.X-1, int(math.Ceil(maxX)))
	y0 := max(b.Min.Y, int(math.Floor(minY)))
	y1 := min(b.Max.Y-1, int(math.Ceil(maxY)))

	baseA := float64(col.A) / 255.0
	sr, sg, sb := float64(col.R), float64(col.G), float64(col.B)

	subOffsets := [4][2]float64{{0.25, 0.25}, {0.75, 0.25}, {0.25, 0.75}, {0.75, 0.75}}

	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			hits := 0
			for _, sub := range subOffsets {
				if pointInPoly(float64(x)+sub[0], float64(y)+sub[1], poly) {
					hits++
				}
			}
			if hits == 0 {
				continue
			}
			sa := baseA * (float64(hits) / 4.0)
			off := img.PixOffset(x, y)
			da := float64(img.Pix[off+3]) / 255.0
			outA := sa + da*(1.0-sa)
			if outA <= 0.0001 {
				continue
			}
			img.Pix[off] = clampU8((sr*sa + float64(img.Pix[off])*da*(1.0-sa)) / outA)
			img.Pix[off+1] = clampU8((sg*sa + float64(img.Pix[off+1])*da*(1.0-sa)) / outA)
			img.Pix[off+2] = clampU8((sb*sa + float64(img.Pix[off+2])*da*(1.0-sa)) / outA)
			img.Pix[off+3] = clampU8(outA * 255.0)
		}
	}
}

func pointInPoly(px, py float64, poly []Point) bool {
	inside := false
	n := len(poly)
	j := n - 1
	for i := 0; i < n; i++ {
		xi, yi := poly[i].X, poly[i].Y
		xj, yj := poly[j].X, poly[j].Y
		if ((yi > py) != (yj > py)) && (px < (xj-xi)*(py-yi)/(yj-yi+1e-12)+xi) {
			inside = !inside
		}
		j = i
	}
	return inside
}

// FloodFill performs a scanline flood fill on the active layer starting at (x, y).
func (c *Canvas) FloodFill(x, y int, fillColor color.NRGBA, tolerance uint8) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.resolveLayerLocked("")
	if l == nil {
		return fmt.Errorf("no active layer")
	}
	if l.Locked {
		return fmt.Errorf("layer %q is locked", l.Name)
	}
	b := l.Image.Bounds()
	if !image.Pt(x, y).In(b) {
		return fmt.Errorf("seed point (%d,%d) out of bounds", x, y)
	}
	c.pushUndoLocked(l)

	off := l.Image.PixOffset(x, y)
	target := color.NRGBA{
		R: l.Image.Pix[off],
		G: l.Image.Pix[off+1],
		B: l.Image.Pix[off+2],
		A: l.Image.Pix[off+3],
	}
	if target == fillColor && tolerance == 0 {
		return nil
	}

	visited := make([]bool, b.Dx()*b.Dy())
	match := func(px, py int) bool {
		idx := (py-b.Min.Y)*b.Dx() + (px - b.Min.X)
		if visited[idx] {
			return false
		}
		po := l.Image.PixOffset(px, py)
		dr := int(l.Image.Pix[po]) - int(target.R)
		dg := int(l.Image.Pix[po+1]) - int(target.G)
		db := int(l.Image.Pix[po+2]) - int(target.B)
		da := int(l.Image.Pix[po+3]) - int(target.A)
		if dr < 0 {
			dr = -dr
		}
		if dg < 0 {
			dg = -dg
		}
		if db < 0 {
			db = -db
		}
		if da < 0 {
			da = -da
		}
		tol := int(tolerance)
		return dr <= tol && dg <= tol && db <= tol && da <= tol
	}

	stack := []image.Point{{X: x, Y: y}}
	for len(stack) > 0 {
		pt := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !match(pt.X, pt.Y) {
			continue
		}
		lx := pt.X
		for lx > b.Min.X && match(lx-1, pt.Y) {
			lx--
		}
		rx := pt.X
		for rx < b.Max.X-1 && match(rx+1, pt.Y) {
			rx++
		}
		for px := lx; px <= rx; px++ {
			visited[(pt.Y-b.Min.Y)*b.Dx()+(px-b.Min.X)] = true
			po := l.Image.PixOffset(px, pt.Y)
			l.Image.Pix[po] = fillColor.R
			l.Image.Pix[po+1] = fillColor.G
			l.Image.Pix[po+2] = fillColor.B
			l.Image.Pix[po+3] = fillColor.A
			if pt.Y > b.Min.Y && match(px, pt.Y-1) {
				stack = append(stack, image.Point{X: px, Y: pt.Y - 1})
			}
			if pt.Y < b.Max.Y-1 && match(px, pt.Y+1) {
				stack = append(stack, image.Point{X: px, Y: pt.Y + 1})
			}
		}
	}
	c.Version++
	return nil
}

// DrawGradient paints a linear or radial gradient across the active layer.
func (c *Canvas) DrawGradient(x1, y1, x2, y2 float64, c1, c2 color.NRGBA, radial bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.resolveLayerLocked("")
	if l == nil {
		return fmt.Errorf("no active layer")
	}
	if l.Locked {
		return fmt.Errorf("layer %q is locked", l.Name)
	}
	c.pushUndoLocked(l)

	dx := x2 - x1
	dy := y2 - y1
	lenSq := dx*dx + dy*dy
	dist := math.Sqrt(lenSq)
	if dist < 1 {
		dist = 1
	}

	b := l.Image.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			var t float64
			if radial {
				t = math.Hypot(float64(x)-x1, float64(y)-y1) / dist
			} else {
				t = ((float64(x)-x1)*dx + (float64(y)-y1)*dy) / math.Max(1, lenSq)
			}
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
			r := float64(c1.R)*(1-t) + float64(c2.R)*t
			g := float64(c1.G)*(1-t) + float64(c2.G)*t
			bl := float64(c1.B)*(1-t) + float64(c2.B)*t
			sa := (float64(c1.A)*(1-t) + float64(c2.A)*t) / 255.0

			off := l.Image.PixOffset(x, y)
			da := float64(l.Image.Pix[off+3]) / 255.0
			outA := sa + da*(1-sa)
			if outA <= 0.0001 {
				continue
			}
			l.Image.Pix[off] = clampU8((r*sa + float64(l.Image.Pix[off])*da*(1-sa)) / outA)
			l.Image.Pix[off+1] = clampU8((g*sa + float64(l.Image.Pix[off+1])*da*(1-sa)) / outA)
			l.Image.Pix[off+2] = clampU8((bl*sa + float64(l.Image.Pix[off+2])*da*(1-sa)) / outA)
			l.Image.Pix[off+3] = clampU8(outA * 255.0)
		}
	}
	c.Version++
	return nil
}

func sampleCatmullRom(pts []Point, stepsPerSeg int) []Point {
	n := len(pts)
	if n <= 1 {
		return pts
	}
	if n == 2 {
		out := make([]Point, 0, stepsPerSeg+1)
		for i := 0; i <= stepsPerSeg; i++ {
			t := float64(i) / float64(stepsPerSeg)
			out = append(out, Point{
				X:        pts[0].X + t*(pts[1].X-pts[0].X),
				Y:        pts[0].Y + t*(pts[1].Y-pts[0].Y),
				Pressure: pts[0].Pressure + t*(pts[1].Pressure-pts[0].Pressure),
			})
		}
		return out
	}

	out := make([]Point, 0, (n-1)*stepsPerSeg+1)
	get := func(i int) Point {
		if i < 0 {
			return pts[0]
		}
		if i >= n {
			return pts[n-1]
		}
		return pts[i]
	}
	for i := 0; i < n-1; i++ {
		p0, p1, p2, p3 := get(i-1), get(i), get(i+1), get(i+2)
		for s := 0; s < stepsPerSeg; s++ {
			t := float64(s) / float64(stepsPerSeg)
			out = append(out, catmullRomPoint(p0, p1, p2, p3, t))
		}
	}
	out = append(out, pts[n-1])
	return out
}

func sampleCatmullRomClosed(pts []Point, stepsPerSeg int) []Point {
	n := len(pts)
	if n < 3 {
		return pts
	}
	out := make([]Point, 0, n*stepsPerSeg)
	for i := 0; i < n; i++ {
		p0 := pts[(i-1+n)%n]
		p1 := pts[i]
		p2 := pts[(i+1)%n]
		p3 := pts[(i+2)%n]
		for s := 0; s < stepsPerSeg; s++ {
			t := float64(s) / float64(stepsPerSeg)
			out = append(out, catmullRomPoint(p0, p1, p2, p3, t))
		}
	}
	return out
}

func catmullRomPoint(p0, p1, p2, p3 Point, t float64) Point {
	t2 := t * t
	t3 := t2 * t
	interp := func(a, b, c, d float64) float64 {
		return 0.5 * ((2 * b) +
			(-a+c)*t +
			(2*a-5*b+4*c-d)*t2 +
			(-a+3*b-3*c+d)*t3)
	}
	return Point{
		X:        interp(p0.X, p1.X, p2.X, p3.X),
		Y:        interp(p0.Y, p1.Y, p2.Y, p3.Y),
		Pressure: p1.Pressure + t*(p2.Pressure-p1.Pressure),
	}
}

// DrawEllipse draws an anti-aliased filled or stroked ellipse on the active layer.
func (c *Canvas) DrawEllipse(cx, cy, rx, ry float64, col color.NRGBA, fill bool, strokeSize float64, symmetryX bool) error {
	if rx <= 0 || ry <= 0 {
		return fmt.Errorf("ellipse radii must be positive")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.resolveLayerLocked("")
	if l == nil {
		return fmt.Errorf("no active layer")
	}
	if l.Locked {
		return fmt.Errorf("layer %q is locked", l.Name)
	}
	c.pushUndoLocked(l)

	c.drawEllipseOnLayerLocked(l.Image, cx, cy, rx, ry, col, fill, strokeSize)
	if symmetryX || c.SymmetryX {
		c.drawEllipseOnLayerLocked(l.Image, float64(c.Width)-cx, cy, rx, ry, col, fill, strokeSize)
	}
	c.Version++
	return nil
}

func (c *Canvas) drawEllipseOnLayerLocked(img *image.NRGBA, cx, cy, rx, ry float64, col color.NRGBA, fill bool, strokeSize float64) {
	if fill {
		b := img.Bounds()
		x0 := max(b.Min.X, int(math.Floor(cx-rx-2)))
		x1 := min(b.Max.X-1, int(math.Ceil(cx+rx+2)))
		y0 := max(b.Min.Y, int(math.Floor(cy-ry-2)))
		y1 := min(b.Max.Y-1, int(math.Ceil(cy+ry+2)))
		baseA := float64(col.A) / 255.0
		sr, sg, sb := float64(col.R), float64(col.G), float64(col.B)
		aaScale := math.Min(rx, ry)
		for y := y0; y <= y1; y++ {
			dy := (float64(y) + 0.5 - cy) / ry
			for x := x0; x <= x1; x++ {
				dx := (float64(x) + 0.5 - cx) / rx
				dist := math.Hypot(dx, dy)
				pxDist := (1.0 - dist) * aaScale
				if pxDist <= -0.75 {
					continue
				}
				cov := 1.0
				if pxDist < 0.75 {
					cov = (pxDist + 0.75) / 1.5
				}
				sa := baseA * cov
				if sa <= 0.001 {
					continue
				}
				off := img.PixOffset(x, y)
				da := float64(img.Pix[off+3]) / 255.0
				outA := sa + da*(1-sa)
				if outA <= 0.0001 {
					continue
				}
				img.Pix[off] = clampU8((sr*sa + float64(img.Pix[off])*da*(1-sa)) / outA)
				img.Pix[off+1] = clampU8((sg*sa + float64(img.Pix[off+1])*da*(1-sa)) / outA)
				img.Pix[off+2] = clampU8((sb*sa + float64(img.Pix[off+2])*da*(1-sa)) / outA)
				img.Pix[off+3] = clampU8(outA * 255.0)
			}
		}
		return
	}

	if strokeSize <= 0 {
		strokeSize = 3
	}
	steps := 64
	pts := make([]Point, 0, steps+1)
	for i := 0; i <= steps; i++ {
		ang := (2 * math.Pi * float64(i)) / float64(steps)
		pts = append(pts, Point{
			X: cx + rx*math.Cos(ang),
			Y: cy + ry*math.Sin(ang),
		})
	}
	c.drawStrokeOnLayerLocked(img, StrokeOpts{
		Brush:   BrushInk,
		Size:    strokeSize,
		Color:   col,
		Opacity: 1.0,
	}, pts)
}

// stampFlatDab paints a directional flat-bristle painterly dab rotated along stroke tangent.
func stampFlatDab(img *image.NRGBA, cx, cy, radius, angle float64, col color.NRGBA, alpha, hardness float64) {
	b := img.Bounds()
	minX := max(b.Min.X, int(math.Floor(cx-radius-2)))
	maxX := min(b.Max.X-1, int(math.Ceil(cx+radius+2)))
	minY := max(b.Min.Y, int(math.Floor(cy-radius-2)))
	maxY := min(b.Max.Y-1, int(math.Ceil(cy+radius+2)))
	if minX > maxX || minY > maxY {
		return
	}
	cosA := math.Cos(-angle)
	sinA := math.Sin(-angle)
	rx := math.Max(1.0, radius*0.42)
	ry := math.Max(1.0, radius)
	sr, sg, sb := float64(col.R), float64(col.G), float64(col.B)

	for y := minY; y <= maxY; y++ {
		dy := float64(y) + 0.5 - cy
		for x := minX; x <= maxX; x++ {
			dx := float64(x) + 0.5 - cx
			lx := dx*cosA - dy*sinA
			ly := dx*sinA + dy*cosA
			d := math.Hypot(lx/rx, ly/ry)
			if d >= 1.0 {
				continue
			}
			var falloff float64
			if d <= hardness {
				falloff = 1.0
			} else {
				t := (d - hardness) / math.Max(0.001, 1.0-hardness)
				falloff = 1.0 - t*t*(3.0-2.0*t)
			}
			// Subtle bristle streaks perpendicular to stroke direction
			bristle := 0.80 + 0.20*math.Sin((ly/ry)*14.0)
			sa := alpha * falloff * bristle
			if sa <= 0.001 {
				continue
			}
			off := img.PixOffset(x, y)
			da := float64(img.Pix[off+3]) / 255.0
			outA := sa + da*(1.0-sa)
			if outA <= 0.0001 {
				continue
			}
			img.Pix[off] = clampU8((sr*sa + float64(img.Pix[off])*da*(1.0-sa)) / outA)
			img.Pix[off+1] = clampU8((sg*sa + float64(img.Pix[off+1])*da*(1.0-sa)) / outA)
			img.Pix[off+2] = clampU8((sb*sa + float64(img.Pix[off+2])*da*(1.0-sa)) / outA)
			img.Pix[off+3] = clampU8(outA * 255.0)
		}
	}
}

func sampleAvgColor(img *image.NRGBA, cx, cy, radius float64) color.NRGBA {
	b := img.Bounds()
	r := max(1, int(math.Ceil(radius)))
	x0, x1 := max(b.Min.X, int(cx)-r), min(b.Max.X-1, int(cx)+r)
	y0, y1 := max(b.Min.Y, int(cy)-r), min(b.Max.Y-1, int(cy)+r)
	var sumR, sumG, sumB, sumA, cnt float64
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			off := img.PixOffset(x, y)
			a := float64(img.Pix[off+3]) / 255.0
			sumR += float64(img.Pix[off]) * a
			sumG += float64(img.Pix[off+1]) * a
			sumB += float64(img.Pix[off+2]) * a
			sumA += a
			cnt++
		}
	}
	if sumA <= 0.001 || cnt == 0 {
		return color.NRGBA{}
	}
	return color.NRGBA{
		R: clampU8(sumR / sumA),
		G: clampU8(sumG / sumA),
		B: clampU8(sumB / sumA),
		A: clampU8((sumA / cnt) * 255.0),
	}
}

func stampSmudgeDab(img *image.NRGBA, cx, cy, radius float64, carry color.NRGBA, strength, hardness float64) color.NRGBA {
	if strength <= 0 || strength > 1 {
		strength = 0.55
	}
	under := sampleAvgColor(img, cx, cy, radius*0.5)
	if carry.A > 0 {
		stampDab(img, cx, cy, radius, carry, strength*0.45*(float64(carry.A)/255.0), hardness, false, false)
	}
	if under.A == 0 {
		return carry
	}
	if carry.A == 0 {
		return under
	}
	mix := 0.28
	return color.NRGBA{
		R: clampU8(float64(carry.R)*(1-mix) + float64(under.R)*mix),
		G: clampU8(float64(carry.G)*(1-mix) + float64(under.G)*mix),
		B: clampU8(float64(carry.B)*(1-mix) + float64(under.B)*mix),
		A: clampU8(float64(carry.A)*(1-mix) + float64(under.A)*mix),
	}
}

// BlurLayer applies a fast separable Gaussian blur to the active layer.
func (c *Canvas) BlurLayer(radius float64) error {
	if radius <= 0 {
		return nil
	}
	if radius > 40 {
		radius = 40
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	l := c.resolveLayerLocked("")
	if l == nil {
		return fmt.Errorf("no active layer")
	}
	if l.Locked {
		return fmt.Errorf("layer %q is locked", l.Name)
	}
	c.pushUndoLocked(l)

	sigma := math.Max(0.6, radius*0.5)
	kRad := int(math.Ceil(sigma * 2.5))
	if kRad < 1 {
		kRad = 1
	}
	kernel := make([]float64, 2*kRad+1)
	var kSum float64
	for i := -kRad; i <= kRad; i++ {
		w := math.Exp(-float64(i*i) / (2 * sigma * sigma))
		kernel[i+kRad] = w
		kSum += w
	}
	for i := range kernel {
		kernel[i] /= kSum
	}

	b := l.Image.Bounds()
	w, h := b.Dx(), b.Dy()
	tmp := make([]float64, w*h*4)

	// Horizontal pass (premultiplied alpha)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var ar, ag, ab, aa float64
			for k := -kRad; k <= kRad; k++ {
				sx := x + k
				if sx < 0 {
					sx = 0
				} else if sx >= w {
					sx = w - 1
				}
				off := l.Image.PixOffset(b.Min.X+sx, b.Min.Y+y)
				kw := kernel[k+kRad]
				a := float64(l.Image.Pix[off+3]) / 255.0
				ar += float64(l.Image.Pix[off]) * a * kw
				ag += float64(l.Image.Pix[off+1]) * a * kw
				ab += float64(l.Image.Pix[off+2]) * a * kw
				aa += a * kw
			}
			idx := (y*w + x) * 4
			tmp[idx], tmp[idx+1], tmp[idx+2], tmp[idx+3] = ar, ag, ab, aa
		}
	}

	// Vertical pass
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var ar, ag, ab, aa float64
			for k := -kRad; k <= kRad; k++ {
				sy := y + k
				if sy < 0 {
					sy = 0
				} else if sy >= h {
					sy = h - 1
				}
				idx := (sy*w + x) * 4
				kw := kernel[k+kRad]
				ar += tmp[idx] * kw
				ag += tmp[idx+1] * kw
				ab += tmp[idx+2] * kw
				aa += tmp[idx+3] * kw
			}
			off := l.Image.PixOffset(b.Min.X+x, b.Min.Y+y)
			if aa <= 0.0005 {
				l.Image.Pix[off], l.Image.Pix[off+1], l.Image.Pix[off+2], l.Image.Pix[off+3] = 0, 0, 0, 0
			} else {
				l.Image.Pix[off] = clampU8(ar / aa)
				l.Image.Pix[off+1] = clampU8(ag / aa)
				l.Image.Pix[off+2] = clampU8(ab / aa)
				l.Image.Pix[off+3] = clampU8(aa * 255.0)
			}
		}
	}
	c.Version++
	return nil
}
