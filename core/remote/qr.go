package remote

import (
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

// FormatQRHalfBlocks encodes content as a QR code and renders it using UTF-8
// half-block characters ('▀', '▄', '█', ' ') with a quiet zone so phone cameras
// can scan it reliably from a terminal.
func FormatQRHalfBlocks(content string) string {
	if content == "" {
		return ""
	}

	q, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		return ""
	}
	q.DisableBorder = false

	bitmap := q.Bitmap()
	if len(bitmap) == 0 {
		return ""
	}

	height := len(bitmap)
	width := len(bitmap[0])

	var b strings.Builder
	// Pre-size roughly: (height/2) lines of (width runes * 3 bytes + newline).
	b.Grow(((height + 1) / 2) * (width*3 + 1))

	for y := 0; y < height; y += 2 {
		if y > 0 {
			b.WriteByte('\n')
		}
		for x := 0; x < width; x++ {
			topDark := bitmap[y][x]
			bottomDark := false
			if y+1 < height {
				bottomDark = bitmap[y+1][x]
			}

			// Map light modules to foreground '█' and dark modules to background ' '
			// so dark terminals display dark modules surrounded by a bright quiet zone.
			switch {
			case !topDark && !bottomDark:
				b.WriteRune('█')
			case !topDark && bottomDark:
				b.WriteRune('▀')
			case topDark && !bottomDark:
				b.WriteRune('▄')
			default:
				b.WriteRune(' ')
			}
		}
	}

	return b.String()
}
