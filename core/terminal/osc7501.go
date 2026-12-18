package terminal

import (
	"encoding/base64"
	"strings"
	"unicode"
)

// OSC7501Report represents one root Program Status Protocol (OSC 7501) report
// emitted by a terminal-hosted agent CLI (e.g., idle, working, blocked, done, error).
type OSC7501Report struct {
	State string `json:"state"`
	App   string `json:"app,omitempty"`
	Kind  string `json:"kind,omitempty"`
	Msg   string `json:"msg,omitempty"`
}

const (
	osc7501MaxLen = 4096
	osc7501Reply  = "\x1b]7501;?\x1b\\"
)

type osc7501State uint8

const (
	oscIdle osc7501State = iota
	oscEsc
	oscBracket
	oscHeader
	oscBody
	oscBodyEsc
)

// osc7501Scanner incrementally scans raw PTY byte chunks for OSC 7501
// sequences, correctly joining sequences split across Read boundaries.
type osc7501Scanner struct {
	state osc7501State
	hdr   []byte
	body  []byte
}

func (s *osc7501Scanner) feed(chunk []byte) (reports []OSC7501Report, sawQuery bool) {
	for _, b := range chunk {
		switch s.state {
		case oscIdle:
			if b == 0x1b {
				s.state = oscEsc
			}
		case oscEsc:
			if b == ']' {
				s.state = oscBracket
				s.hdr = s.hdr[:0]
			} else if b == 0x1b {
				s.state = oscEsc
			} else {
				s.state = oscIdle
			}
		case oscBracket:
			if b == ';' {
				if string(s.hdr) == "7501" {
					s.state = oscBody
					s.body = s.body[:0]
				} else {
					s.state = oscIdle
				}
			} else if b >= '0' && b <= '9' && len(s.hdr) < 8 {
				s.hdr = append(s.hdr, b)
			} else if b == 0x1b {
				s.state = oscEsc
			} else {
				s.state = oscIdle
			}
		case oscBody:
			if b == 0x07 { // BEL terminator
				if rep, isQ, ok := parseOSC7501Body(s.body); isQ {
					sawQuery = true
				} else if ok {
					reports = append(reports, rep)
				}
				s.state = oscIdle
				s.body = s.body[:0]
			} else if b == 0x1b {
				s.state = oscBodyEsc
			} else if len(s.body) < osc7501MaxLen {
				s.body = append(s.body, b)
			} else {
				// Drop oversized sequences cleanly.
				s.state = oscIdle
				s.body = s.body[:0]
			}
		case oscBodyEsc:
			if b == '\\' { // ST terminator (ESC \)
				if rep, isQ, ok := parseOSC7501Body(s.body); isQ {
					sawQuery = true
				} else if ok {
					reports = append(reports, rep)
				}
				s.state = oscIdle
				s.body = s.body[:0]
			} else if b == 0x1b {
				s.state = oscBodyEsc
			} else {
				s.state = oscIdle
				s.body = s.body[:0]
			}
		}
	}
	return reports, sawQuery
}

func parseOSC7501Body(raw []byte) (rep OSC7501Report, isQuery bool, ok bool) {
	body := string(raw)
	if body == "?" {
		return OSC7501Report{}, true, false
	}
	for _, part := range strings.Split(body, ":") {
		if part == "" {
			continue
		}
		k, v, found := strings.Cut(part, "=")
		if !found {
			return OSC7501Report{}, false, false
		}
		switch k {
		case "id":
			// Non-root records belong to sub-programs; ignore per spec.
			return OSC7501Report{}, false, false
		case "state":
			rep.State = v
		case "app":
			rep.App = v
		case "kind":
			rep.Kind = v
		case "msg":
			decoded, valid := decodeOSC7501Msg(v)
			if !valid {
				return OSC7501Report{}, false, false
			}
			rep.Msg = decoded
		}
	}
	switch rep.State {
	case "idle", "working", "blocked", "done", "error":
		return rep, false, true
	default:
		return OSC7501Report{}, false, false
	}
}

func decodeOSC7501Msg(encoded string) (string, bool) {
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(encoded, "="))
	if err != nil {
		return "", false
	}
	msg := string(data)
	for _, r := range msg {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return msg, true
}
