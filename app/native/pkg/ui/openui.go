package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// openUIVal represents a parsed value in the OpenUI DSL.
type openUIVal struct {
	Kind   string // "string", "number", "bool", "array", "node", "action", "ref"
	Str    string
	Num    float64
	Bool   bool
	Arr    []openUIVal
	Node   *OpenUINode
	Act    *OpenUIAction
	RefKey string
}

// OpenUIAction represents an interactive action expression like @send_prompt("...").
type OpenUIAction struct {
	Kind string // "send_prompt", "copy", "open_url", "run_command"
	Arg  string
}

// OpenUINode represents a single OpenUI component call.
type OpenUINode struct {
	Component string
	Args      []openUIVal
}

type openUIParser struct {
	src string
	pos int
}

func (p *openUIParser) skipWS() {
	for p.pos < len(p.src) {
		r := rune(p.src[p.pos])
		if unicode.IsSpace(r) {
			p.pos++
			continue
		}
		if p.pos+1 < len(p.src) && p.src[p.pos] == '/' && p.src[p.pos+1] == '/' {
			for p.pos < len(p.src) && p.src[p.pos] != '\n' {
				p.pos++
			}
			continue
		}
		break
	}
}

func (p *openUIParser) parseIdent() string {
	p.skipWS()
	start := p.pos
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			p.pos++
		} else {
			break
		}
	}
	return p.src[start:p.pos]
}

func (p *openUIParser) parseString() (string, error) {
	quote := p.src[p.pos]
	p.pos++
	var b strings.Builder
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		p.pos++
		if c == '\\' && p.pos < len(p.src) {
			esc := p.src[p.pos]
			p.pos++
			switch esc {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case '"', '\'', '\\':
				b.WriteByte(esc)
			default:
				b.WriteByte(esc)
			}
			continue
		}
		if c == quote {
			return b.String(), nil
		}
		b.WriteByte(c)
	}
	return b.String(), nil
}

func (p *openUIParser) parseValue() (openUIVal, error) {
	p.skipWS()
	if p.pos >= len(p.src) {
		return openUIVal{}, fmt.Errorf("unexpected end of input")
	}
	c := p.src[p.pos]
	if c == '"' || c == '\'' {
		s, err := p.parseString()
		return openUIVal{Kind: "string", Str: s}, err
	}
	if c == '[' {
		p.pos++
		var arr []openUIVal
		for {
			p.skipWS()
			if p.pos >= len(p.src) {
				break
			}
			if p.src[p.pos] == ']' {
				p.pos++
				break
			}
			v, err := p.parseValue()
			if err != nil {
				return openUIVal{}, err
			}
			arr = append(arr, v)
			p.skipWS()
			if p.pos < len(p.src) && p.src[p.pos] == ',' {
				p.pos++
			}
		}
		return openUIVal{Kind: "array", Arr: arr}, nil
	}
	if c == '@' {
		p.pos++
		kind := p.parseIdent()
		p.skipWS()
		var arg string
		if p.pos < len(p.src) && p.src[p.pos] == '(' {
			p.pos++
			p.skipWS()
			if p.pos < len(p.src) && (p.src[p.pos] == '"' || p.src[p.pos] == '\'') {
				arg, _ = p.parseString()
			}
			for p.pos < len(p.src) && p.src[p.pos] != ')' {
				p.pos++
			}
			if p.pos < len(p.src) && p.src[p.pos] == ')' {
				p.pos++
			}
		}
		return openUIVal{Kind: "action", Act: &OpenUIAction{Kind: kind, Arg: arg}}, nil
	}
	if (c >= '0' && c <= '9') || c == '-' {
		start := p.pos
		if c == '-' {
			p.pos++
		}
		for p.pos < len(p.src) && ((p.src[p.pos] >= '0' && p.src[p.pos] <= '9') || p.src[p.pos] == '.') {
			p.pos++
		}
		numStr := p.src[start:p.pos]
		if f, err := strconv.ParseFloat(numStr, 64); err == nil {
			return openUIVal{Kind: "number", Num: f, Str: numStr}, nil
		}
		return openUIVal{Kind: "string", Str: numStr}, nil
	}

	ident := p.parseIdent()
	if ident == "" {
		return openUIVal{}, fmt.Errorf("unexpected char %q", c)
	}
	if ident == "true" {
		return openUIVal{Kind: "bool", Bool: true, Str: "true"}, nil
	}
	if ident == "false" {
		return openUIVal{Kind: "bool", Bool: false, Str: "false"}, nil
	}
	p.skipWS()
	if p.pos < len(p.src) && p.src[p.pos] == '(' {
		p.pos++
		var args []openUIVal
		for {
			p.skipWS()
			if p.pos >= len(p.src) {
				break
			}
			if p.src[p.pos] == ')' {
				p.pos++
				break
			}
			arg, err := p.parseValue()
			if err != nil {
				return openUIVal{}, err
			}
			args = append(args, arg)
			p.skipWS()
			if p.pos < len(p.src) && p.src[p.pos] == ',' {
				p.pos++
			}
		}
		return openUIVal{Kind: "node", Node: &OpenUINode{Component: ident, Args: args}}, nil
	}
	return openUIVal{Kind: "ref", RefKey: ident, Str: ident}, nil
}

// ParseOpenUI parses an OpenUI DSL block and returns the resolved root node.
func ParseOpenUI(src string) (*OpenUINode, error) {
	p := &openUIParser{src: src}
	vars := make(map[string]openUIVal)
	var firstKey string

	for {
		p.skipWS()
		if p.pos >= len(p.src) {
			break
		}
		name := p.parseIdent()
		if name == "" {
			p.pos++
			continue
		}
		p.skipWS()
		if p.pos < len(p.src) && p.src[p.pos] == '=' {
			p.pos++
			val, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			vars[name] = val
			if firstKey == "" {
				firstKey = name
			}
		} else if p.pos < len(p.src) && p.src[p.pos] == '(' {
			// Bare expression without `root = `
			p.pos -= len(name)
			val, err := p.parseValue()
			if err == nil && val.Node != nil {
				vars["root"] = val
				if firstKey == "" {
					firstKey = "root"
				}
			}
		}
	}

	rootVal, ok := vars["root"]
	if !ok && firstKey != "" {
		rootVal = vars[firstKey]
		ok = true
	}
	if !ok {
		return nil, fmt.Errorf("no root component defined")
	}

	var resolveVal func(v openUIVal, depth int) openUIVal
	resolveVal = func(v openUIVal, depth int) openUIVal {
		if depth > 16 {
			return v
		}
		switch v.Kind {
		case "ref":
			if target, exists := vars[v.RefKey]; exists {
				return resolveVal(target, depth+1)
			}
			return v
		case "array":
			out := make([]openUIVal, len(v.Arr))
			for i, item := range v.Arr {
				out[i] = resolveVal(item, depth+1)
			}
			v.Arr = out
			return v
		case "node":
			if v.Node != nil {
				cp := &OpenUINode{
					Component: v.Node.Component,
					Args:      make([]openUIVal, len(v.Node.Args)),
				}
				for i, a := range v.Node.Args {
					cp.Args[i] = resolveVal(a, depth+1)
				}
				v.Node = cp
			}
			return v
		default:
			return v
		}
	}

	resolved := resolveVal(rootVal, 0)
	if resolved.Node == nil {
		return nil, fmt.Errorf("root is not a component")
	}
	return resolved.Node, nil
}

var (
	openUISourceMu   sync.Mutex
	openUISourceOpen = make(map[string]bool)
)

func (v openUIVal) asString() string {
	switch v.Kind {
	case "string":
		return v.Str
	case "number":
		return v.Str
	case "bool":
		return v.Str
	case "ref":
		return v.RefKey
	default:
		return v.Str
	}
}

func (v openUIVal) asFloat() (float64, bool) {
	if v.Kind == "number" {
		return v.Num, true
	}
	if v.Kind == "string" {
		f, err := strconv.ParseFloat(strings.TrimSpace(v.Str), 64)
		return f, err == nil
	}
	return 0, false
}

func (a *AppUI) renderMarkdownOpenUIBlock(c *ui.Context, tc theme.ThemeColors, b *markdown.CodeBlockView) {
	raw := b.Code()
	root, err := ParseOpenUI(raw)
	if err != nil || root == nil {
		a.renderMarkdownCodeBlock(c, tc, b)
		return
	}

	blockKey := fmt.Sprintf("opui-%x", len(raw)+int(raw[0])*31)
	openUISourceMu.Lock()
	showSource := openUISourceOpen[blockKey]
	openUISourceMu.Unlock()

	ui.Column(c.Key(blockKey)).Gap(6).Padding(4, 0).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "OpenUI").FontSize(10).FontWeight(600).TextColor(tc.TextMuted)
			ui.Box(c).Grow(1)
			srcBtn := ui.Row(c.Key(blockKey+"-src")).Height(20).Padding(0, 7).Radius(5).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6))
			if srcBtn.Hovered() {
				srcBtn.Background(tc.Text.Alpha(0.06))
			}
			srcBtn.Children(func() {
				lbl := "Source"
				if showSource {
					lbl = "Preview"
				}
				ui.Text(c, lbl).FontSize(10).TextColor(tc.TextMuted)
			})
			if srcBtn.Clicked() {
				openUISourceMu.Lock()
				openUISourceOpen[blockKey] = !showSource
				openUISourceMu.Unlock()
			}
		})

		if showSource {
			a.renderMarkdownCodeBlock(c, tc, b)
			return
		}
		a.renderOpenUINode(c, tc, root, blockKey+"-root")
	})
}

func (a *AppUI) renderOpenUINode(c *ui.Context, tc theme.ThemeColors, n *OpenUINode, key string) {
	if n == nil {
		return
	}
	comp := strings.ToLower(strings.TrimSpace(n.Component))
	argAt := func(idx int) openUIVal {
		if idx >= 0 && idx < len(n.Args) {
			return n.Args[idx]
		}
		return openUIVal{}
	}

	switch comp {
	case "card":
		title := argAt(1).asString()
		subtitle := argAt(2).asString()
		ui.Column(c.Key(key)).Padding(14).Gap(10).Radius(12).
			Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Children(func() {
			if title != "" || subtitle != "" {
				ui.Column(c).Gap(2).Children(func() {
					if title != "" {
						ui.Text(c, title).FontSize(13.5).FontWeight(600).TextColor(tc.Text)
					}
					if subtitle != "" {
						ui.Text(c, subtitle).FontSize(11.5).TextColor(tc.TextMuted)
					}
				})
			}
			a.renderOpenUIChildren(c, tc, argAt(0), key+"-c")
		})

	case "stack":
		dir := strings.ToLower(argAt(1).asString())
		if dir == "horizontal" || dir == "row" {
			ui.Row(c.Key(key)).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
				a.renderOpenUIChildren(c, tc, argAt(0), key+"-s")
			})
		} else {
			ui.Column(c.Key(key)).Gap(8).Children(func() {
				a.renderOpenUIChildren(c, tc, argAt(0), key+"-s")
			})
		}

	case "text":
		ui.Text(c.Key(key), argAt(0).asString()).FontSize(12).TextColor(tc.SecondaryForeground)

	case "heading":
		lvl := 2
		if f, ok := argAt(1).asFloat(); ok && f >= 1 && f <= 4 {
			lvl = int(f)
		}
		sz := float32(15)
		switch lvl {
		case 1:
			sz = 18
		case 3:
			sz = 13.5
		case 4:
			sz = 12.5
		}
		ui.Text(c.Key(key), argAt(0).asString()).FontSize(sz).FontWeight(600).TextColor(tc.Text)

	case "metric":
		label := argAt(0).asString()
		val := argAt(1).asString()
		trend := strings.ToLower(argAt(2).asString())
		ui.Column(c.Key(key)).Padding(10, 12).Gap(3).Radius(9).MinWidth(120).
			Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.75)).Children(func() {
			ui.Text(c, label).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, val).FontSize(14).FontWeight(700).TextColor(tc.Text).SingleLine()
				switch trend {
				case "up":
					ui.Text(c, "↑").FontSize(11).FontWeight(700).TextColor(tc.Success)
				case "down":
					ui.Text(c, "↓").FontSize(11).FontWeight(700).TextColor(tc.Error)
				case "flat", "neutral":
					ui.Text(c, "→").FontSize(11).TextColor(tc.TextMuted)
				}
			})
		})

	case "badge":
		txt := argAt(0).asString()
		tone := strings.ToLower(argAt(1).asString())
		col := tc.TextMuted
		switch tone {
		case "success":
			col = tc.Success
		case "warning":
			col = tc.Warning
		case "danger", "error":
			col = tc.Error
		case "info":
			col = tc.Info
		case "primary":
			col = tc.Accent
		}
		Badge(c, tc, txt, col)

	case "button":
		lbl := argAt(0).asString()
		act := argAt(1).Act
		btn := ui.Row(c.Key(key)).Height(28).Padding(0, 12).Radius(7).Gap(6).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Accent)
		if btn.Hovered() {
			btn.Opacity(0.9)
		}
		btn.Children(func() {
			ui.Text(c, lbl).FontSize(11.5).FontWeight(600).TextColor(tc.AccentForeground).SingleLine()
		})
		if btn.Clicked() && act != nil {
			a.executeOpenUIAction(c, act)
		}

	case "table":
		headers := argAt(0).Arr
		rows := argAt(1).Arr
		ui.Column(c.Key(key)).Radius(9).Background(tc.Surface).
			BorderWidth(1).BorderColor(tc.Border.Alpha(0.75)).Clip().Children(func() {
			if len(headers) > 0 {
				ui.Row(c).Padding(7, 10).Gap(8).Background(tc.SurfaceRaised).
					BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
					for _, h := range headers {
						ui.Text(c, h.asString()).FontSize(11).FontWeight(600).TextColor(tc.TextMuted).Grow(1).SingleLine()
					}
				})
			}
			for ri, rv := range rows {
				bg := tc.Surface
				if ri%2 == 1 {
					bg = tc.Canvas.Alpha(0.35)
				}
				ui.Row(c.Key(fmt.Sprintf("%s-r%d", key, ri))).Padding(7, 10).Gap(8).Background(bg).
					BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.35)).Children(func() {
					for _, cell := range rv.Arr {
						ui.Text(c, cell.asString()).FontSize(11.5).TextColor(tc.Text).Grow(1)
					}
				})
			}
		})

	case "list":
		items := argAt(0).Arr
		ui.Column(c.Key(key)).Gap(4).Children(func() {
			for i, it := range items {
				ui.Row(c.Key(fmt.Sprintf("%s-l%d", key, i))).Gap(6).AlignItems(ui.Start).Children(func() {
					ui.Text(c, "•").FontSize(12).TextColor(tc.TextMuted)
					if it.Node != nil {
						a.renderOpenUINode(c, tc, it.Node, fmt.Sprintf("%s-ln%d", key, i))
					} else {
						ui.Text(c, it.asString()).FontSize(12).TextColor(tc.SecondaryForeground).Grow(1)
					}
				})
			}
		})

	case "divider":
		ui.Box(c.Key(key)).FillWidth().Height(1).Background(tc.Border.Alpha(0.6))

	case "image":
		url := argAt(0).asString()
		alt := argAt(1).asString()
		if alt == "" {
			alt = url
		}
		row := ui.Row(c.Key(key)).Padding(8, 10).Gap(6).Radius(8).AlignItems(ui.Center).
			Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
		row.Children(func() {
			ui.Icon(c, icons.TablerPhoto).Width(14).Height(14).TextColor(tc.Accent)
			ui.Text(c, alt).FontSize(11.5).TextColor(tc.Accent).SingleLine().Grow(1)
		})
		if row.Clicked() && url != "" {
			a.openBrowserTab(url)
		}

	case "progressbar", "gauge":
		lbl := argAt(0).asString()
		val, _ := argAt(1).asFloat()
		maxVal, ok := argAt(2).asFloat()
		if !ok || maxVal <= 0 {
			maxVal = 100
		}
		pct := math.Max(0, math.Min(1, val/maxVal))
		ui.Column(c.Key(key)).Gap(4).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, lbl).FontSize(11).TextColor(tc.Text).Grow(1)
				ui.Text(c, fmt.Sprintf("%.0f%%", pct*100)).FontSize(11).Font("monospace").TextColor(tc.TextMuted)
			})
			ui.Box(c).FillWidth().Height(8).Radius(4).Background(tc.Surface).Clip().Children(func() {
				ui.Box(c).FillHeight().Width(float32(pct * 240)).Radius(4).Background(tc.Accent)
			})
		})

	case "barchart":
		a.renderOpenUIBarChart(c, tc, argAt(0).Arr, argAt(1).Arr, argAt(2).asString(), key)

	case "linechart":
		a.renderOpenUILineChart(c, tc, argAt(0).Arr, argAt(1).Arr, argAt(2).asString(), key)

	case "chart":
		chartType := strings.ToLower(argAt(0).asString())
		if chartType == "line" || chartType == "spark" {
			a.renderOpenUILineChart(c, tc, argAt(1).Arr, argAt(2).Arr, argAt(3).asString(), key)
		} else {
			a.renderOpenUIBarChart(c, tc, argAt(1).Arr, argAt(2).Arr, argAt(3).asString(), key)
		}

	case "graph":
		a.renderOpenUIGraph(c, tc, argAt(0).Arr, argAt(1).Arr, argAt(2).asString(), key)
	}
}

func (a *AppUI) renderOpenUIChildren(c *ui.Context, tc theme.ThemeColors, v openUIVal, key string) {
	if v.Node != nil {
		a.renderOpenUINode(c, tc, v.Node, key+"-0")
		return
	}
	for i, item := range v.Arr {
		if item.Node != nil {
			a.renderOpenUINode(c, tc, item.Node, fmt.Sprintf("%s-%d", key, i))
		}
	}
}

func (a *AppUI) renderOpenUIBarChart(c *ui.Context, tc theme.ThemeColors, labels, values []openUIVal, title, key string) {
	maxVal := 1.0
	nums := make([]float64, len(values))
	for i, v := range values {
		f, _ := v.asFloat()
		nums[i] = f
		if f > maxVal {
			maxVal = f
		}
	}
	ui.Column(c.Key(key)).Padding(10, 12).Gap(6).Radius(9).
		Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.75)).Children(func() {
		if title != "" {
			ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(tc.Text)
		}
		for i, val := range nums {
			lbl := fmt.Sprintf("#%d", i+1)
			if i < len(labels) {
				lbl = labels[i].asString()
			}
			ratio := float32(math.Max(0.03, math.Min(1, val/maxVal)))
			col := tc.Accent
			if len(tc.GraphColors) > 0 {
				col = tc.GraphColors[i%len(tc.GraphColors)]
			}
			ui.Row(c.Key(fmt.Sprintf("%s-b%d", key, i))).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, lbl).FontSize(11).TextColor(tc.TextMuted).Width(90).SingleLine()
				ui.Box(c).Grow(1).Height(10).Radius(5).Background(tc.Canvas.Alpha(0.5)).Clip().Children(func() {
					ui.Box(c).FillHeight().Width(ratio * 220).Radius(5).Background(col)
				})
				ui.Text(c, fmt.Sprintf("%.4g", val)).FontSize(10.5).Font("monospace").TextColor(tc.Text).Width(48)
			})
		}
	})
}

func (a *AppUI) renderOpenUILineChart(c *ui.Context, tc theme.ThemeColors, labels, values []openUIVal, title, key string) {
	nums := make([]float64, len(values))
	minV, maxV := math.Inf(1), math.Inf(-1)
	for i, v := range values {
		f, _ := v.asFloat()
		nums[i] = f
		if f < minV {
			minV = f
		}
		if f > maxV {
			maxV = f
		}
	}
	if len(nums) == 0 {
		return
	}
	if maxV <= minV {
		maxV = minV + 1
	}

	ui.Column(c.Key(key)).Padding(10, 12).Gap(6).Radius(9).
		Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.75)).Children(func() {
		if title != "" {
			ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(tc.Text)
		}
		canvas := ui.Box(c.Key(key + "-canvas")).FillWidth().Height(96)
		canvas.Draw(func(p *ui.Painter, box ui.Rect) {
			if len(nums) == 1 {
				p.Fill(ui.Rect{X: box.X + box.W/2 - 4, Y: box.Y + box.H/2 - 4, W: 8, H: 8}, tc.Accent, 4)
				return
			}
			padX := float32(10)
			padY := float32(10)
			w := box.W - padX*2
			h := box.H - padY*2
			stepX := w / float32(len(nums)-1)
			pts := make([]ui.Point, len(nums))
			for i, v := range nums {
				norm := float32((v - minV) / (maxV - minV))
				pts[i] = ui.Point{
					X: box.X + padX + float32(i)*stepX,
					Y: box.Y + padY + (1-norm)*h,
				}
			}
			// Subtle vertical area bars + interpolated line segments + data points
			for i := 0; i < len(pts); i++ {
				barH := (box.Y + box.H - padY) - pts[i].Y
				if barH > 0 {
					p.Fill(ui.Rect{X: pts[i].X - 2, Y: pts[i].Y, W: 4, H: barH}, tc.Accent.Alpha(0.14), 2)
				}
				if i > 0 {
					a, b := pts[i-1], pts[i]
					dx, dy := b.X-a.X, b.Y-a.Y
					steps := int(math.Hypot(float64(dx), float64(dy)) / 2)
					if steps < 4 {
						steps = 4
					}
					for s := 0; s <= steps; s++ {
						t := float32(s) / float32(steps)
						x := a.X + dx*t
						y := a.Y + dy*t
						p.Fill(ui.Rect{X: x - 1, Y: y - 1, W: 2.2, H: 2.2}, tc.Accent, 1.1)
					}
				}
			}
			for _, pt := range pts {
				p.Fill(ui.Rect{X: pt.X - 3.5, Y: pt.Y - 3.5, W: 7, H: 7}, tc.Accent, 3.5)
			}
		})
		if len(labels) > 0 {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, labels[0].asString()).FontSize(10).TextColor(tc.TextMuted).Grow(1)
				ui.Text(c, labels[len(labels)-1].asString()).FontSize(10).TextColor(tc.TextMuted)
			})
		}
	})
}

func (a *AppUI) renderOpenUIGraph(c *ui.Context, tc theme.ThemeColors, nodes, edges []openUIVal, title, key string) {
	ui.Column(c.Key(key)).Padding(10, 12).Gap(8).Radius(9).
		Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.75)).Children(func() {
		if title != "" {
			ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(tc.Text)
		}
		if len(nodes) > 0 {
			ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
				for i, n := range nodes {
					col := tc.Accent
					if len(tc.GraphColors) > 0 {
						col = tc.GraphColors[i%len(tc.GraphColors)]
					}
					ui.Row(c.Key(fmt.Sprintf("%s-gn%d", key, i))).Height(24).Padding(0, 9).Gap(5).Radius(6).
						AlignItems(ui.Center).Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(col.Alpha(0.5)).Children(func() {
						ui.Box(c).Size(6, 6).Radius(3).Background(col)
						ui.Text(c, n.asString()).FontSize(11).FontWeight(500).TextColor(tc.Text).SingleLine()
					})
				}
			})
		}
		if len(edges) > 0 {
			ui.Column(c).Gap(3).Children(func() {
				for i, e := range edges {
					if len(e.Arr) >= 2 {
						lbl := e.Arr[0].asString() + "  →  " + e.Arr[1].asString()
						if len(e.Arr) >= 3 && e.Arr[2].asString() != "" {
							lbl += "  (" + e.Arr[2].asString() + ")"
						}
						ui.Text(c.Key(fmt.Sprintf("%s-ge%d", key, i)), lbl).FontSize(11).Font("monospace").TextColor(tc.TextMuted)
					}
				}
			})
		}
	})
}

func (a *AppUI) executeOpenUIAction(c *ui.Context, act *OpenUIAction) {
	if act == nil {
		return
	}
	switch strings.ToLower(act.Kind) {
	case "send_prompt":
		if a.Agent != nil && strings.TrimSpace(act.Arg) != "" {
			a.Agent.InputText = act.Arg
			a.Agent.TriggerTurn(act.Arg)
			a.Agent.InputText = ""
		}
	case "copy":
		if act.Arg != "" {
			mygo.Clipboard.WriteText(act.Arg)
			c.AddToast(ui.Toast{Title: "Copied", Description: act.Arg, Type: "info"})
		}
	case "open_url":
		if act.Arg != "" {
			a.openBrowserTab(act.Arg)
		}
	case "run_command":
		if ts := a.activeTerminal(); ts != nil && act.Arg != "" {
			a.ShowAgentBottomTerminal = true
			ts.SendInput(act.Arg + "\n")
		}
	}
}
