package voice

import "testing"

func TestParseAutoSend(t *testing.T) {
	cases := []struct {
		in       string
		wantText string
		wantSend bool
	}{
		{"tolong fix bug ini sudah", "tolong fix bug ini", true},
		{"cek test di core kirim.", "cek test di core", true},
		{"run build enter!", "run build", true},
		{"sudah", "", true},
		{"halo agent apa kabar", "halo agent apa kabar", false},
		{"", "", false},
	}
	for _, tc := range cases {
		got, send := ParseAutoSend(tc.in)
		if got != tc.wantText || send != tc.wantSend {
			t.Errorf("ParseAutoSend(%q) = (%q, %v), want (%q, %v)", tc.in, got, send, tc.wantText, tc.wantSend)
		}
	}
}
