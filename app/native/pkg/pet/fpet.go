package pet

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

const fpetMagic = "FPET"

// FPETHeader describes the dimensions and timing of an .fpet clip.
type FPETHeader struct {
	Width      int
	Height     int
	FPS        int
	FrameCount int
}

// Duration returns the total playback duration of the clip.
func (h FPETHeader) Duration() time.Duration {
	if h.FPS <= 0 || h.FrameCount <= 0 {
		return 0
	}
	return time.Duration(h.FrameCount) * time.Second / time.Duration(h.FPS)
}

// ParseFPETHeader reads the 12-byte header of an .fpet clip without
// decompressing its frame payload.
func ParseFPETHeader(data []byte) (FPETHeader, error) {
	if len(data) < 12 {
		return FPETHeader{}, errors.New("fpet: truncated header")
	}
	if string(data[:4]) != fpetMagic {
		return FPETHeader{}, fmt.Errorf("fpet: invalid magic %q", string(data[:4]))
	}
	return FPETHeader{
		Width:      int(binary.LittleEndian.Uint16(data[4:6])),
		Height:     int(binary.LittleEndian.Uint16(data[6:8])),
		FPS:        int(binary.LittleEndian.Uint16(data[8:10])),
		FrameCount: int(binary.LittleEndian.Uint16(data[10:12])),
	}, nil
}

// FPETDecoder implements ui.VideoDecoder for .fpet (raw deflate XOR-delta
// RGBA) clips with full 8-bit alpha transparency.
type FPETDecoder struct {
	mu       sync.Mutex
	hdr      FPETHeader
	payload  []byte // raw deflate stream (bytes after 12-byte header)
	reader   io.ReadCloser
	idx      int
	frame    *image.RGBA
	delta    []byte
	frameDur time.Duration
}

// NewFPETDecoder creates a ui.VideoDecoder for an .fpet byte slice.
func NewFPETDecoder(data []byte) (*FPETDecoder, error) {
	hdr, err := ParseFPETHeader(data)
	if err != nil {
		return nil, err
	}
	if hdr.Width <= 0 || hdr.Height <= 0 || hdr.FrameCount <= 0 || hdr.FPS <= 0 {
		return nil, fmt.Errorf("fpet: invalid dimensions %+v", hdr)
	}
	byteCount := hdr.Width * hdr.Height * 4
	d := &FPETDecoder{
		hdr:      hdr,
		payload:  data[12:],
		frame:    image.NewRGBA(image.Rect(0, 0, hdr.Width, hdr.Height)),
		delta:    make([]byte, byteCount),
		frameDur: time.Second / time.Duration(hdr.FPS),
	}
	if err := d.Rewind(); err != nil {
		return nil, err
	}
	return d, nil
}

// Header returns the parsed clip header.
func (d *FPETDecoder) Header() FPETHeader {
	return d.hdr
}

// Next decodes the next frame, returning io.EOF after the last frame.
func (d *FPETDecoder) Next() (ui.VideoFrame, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.idx >= d.hdr.FrameCount {
		return ui.VideoFrame{}, io.EOF
	}
	if d.reader == nil {
		return ui.VideoFrame{}, errors.New("fpet: decoder not initialized")
	}
	if _, err := io.ReadFull(d.reader, d.delta); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return ui.VideoFrame{}, io.EOF
		}
		return ui.VideoFrame{}, err
	}

	pix := d.frame.Pix
	for i, b := range d.delta {
		pix[i] ^= b
	}
	d.idx++

	return ui.VideoFrame{
		Image:    d.frame,
		Duration: d.frameDur,
	}, nil
}

// Rewind resets the decoder to the first frame.
func (d *FPETDecoder) Rewind() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.reader != nil {
		_ = d.reader.Close()
	}
	d.reader = flate.NewReader(bytes.NewReader(d.payload))
	d.idx = 0
	clear(d.frame.Pix)
	return nil
}
