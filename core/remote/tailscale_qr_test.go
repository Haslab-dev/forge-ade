package remote

import (
	"strings"
	"testing"
)

func TestParseTailscaleDNSName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "running with trailing dot",
			input: `{"BackendState":"Running","Self":{"DNSName":"macbook-pro.tail1234.ts.net."}}`,
			want:  "macbook-pro.tail1234.ts.net",
		},
		{
			name:  "running without trailing dot",
			input: `{"BackendState":"Running","Self":{"DNSName":"linux-box.ts.net"}}`,
			want:  "linux-box.ts.net",
		},
		{
			name:    "stopped state",
			input:   `{"BackendState":"Stopped","Self":{"DNSName":"macbook-pro.tail1234.ts.net."}}`,
			wantErr: true,
		},
		{
			name:    "needs login state",
			input:   `{"BackendState":"NeedsLogin","Self":{"DNSName":""}}`,
			wantErr: true,
		},
		{
			name:    "running but empty dns name",
			input:   `{"BackendState":"Running","Self":{"DNSName":"."}}`,
			wantErr: true,
		},
		{
			name:    "invalid json",
			input:   `{not json`,
			wantErr: true,
		},
		{
			name:    "empty input",
			input:   `   `,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseTailscaleDNSName([]byte(tc.input))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestExtractPort(t *testing.T) {
	tests := []struct {
		addr string
		want string
	}{
		{"127.0.0.1:42115", "42115"},
		{":9000", "9000"},
		{"[::1]:8443", "8443"},
		{"", "42115"},
		{"invalid", "42115"},
	}

	for _, tc := range tests {
		if got := extractPort(tc.addr, defaultRemotePort); got != tc.want {
			t.Errorf("extractPort(%q) = %q, want %q", tc.addr, got, tc.want)
		}
	}
}

func TestFormatQRHalfBlocks(t *testing.T) {
	if got := FormatQRHalfBlocks(""); got != "" {
		t.Fatalf("expected empty output for empty content, got %q", got)
	}

	url := "https://forge-ade-remote.pages.dev/#host=https%3A%2F%2Fmac.ts.net&token=fgd_test123"
	qr := FormatQRHalfBlocks(url)
	if qr == "" {
		t.Fatal("expected non-empty QR output")
	}

	lines := strings.Split(qr, "\n")
	if len(lines) < 10 {
		t.Fatalf("expected at least 10 lines in QR output, got %d", len(lines))
	}

	width := len([]rune(lines[0]))
	if width < 20 {
		t.Fatalf("expected QR width >= 20, got %d", width)
	}

	// Verify quiet zone on top border.
	for _, r := range lines[0] {
		if r != '█' {
			t.Fatalf("expected top quiet zone to be '█', got %q", r)
		}
	}

	// Verify uniform width and only valid half-block characters.
	hasUpperHalf := false
	hasLowerHalf := false
	hasSpace := false
	for i, line := range lines {
		runes := []rune(line)
		if len(runes) != width {
			t.Fatalf("line %d has width %d, want %d", i, len(runes), width)
		}
		if runes[0] != '█' || runes[width-1] != '█' {
			t.Fatalf("line %d missing side quiet zone: first=%q last=%q", i, runes[0], runes[width-1])
		}
		for _, r := range runes {
			switch r {
			case '█':
			case '▀':
				hasUpperHalf = true
			case '▄':
				hasLowerHalf = true
			case ' ':
				hasSpace = true
			default:
				t.Fatalf("unexpected rune %q in QR output", r)
			}
		}
	}

	if !hasUpperHalf || !hasLowerHalf || !hasSpace {
		t.Fatalf("expected QR output to use half-block characters (upper=%v, lower=%v, space=%v)", hasUpperHalf, hasLowerHalf, hasSpace)
	}
}
