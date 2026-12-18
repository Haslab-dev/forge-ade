package terminal

import "testing"

func TestOSC7501ScannerRootReports(t *testing.T) {
	var s osc7501Scanner
	got, query := s.feed([]byte("x\x1b]7501;state=working:app=claude-code\x1b\\y\x1b]7501;state=blocked:kind=permission:msg=aGk=\x07"))
	want := []OSC7501Report{
		{State: "working", App: "claude-code"},
		{State: "blocked", Kind: "permission", Msg: "hi"},
	}
	if query || len(got) != len(want) {
		t.Fatalf("got %+v query=%v, want %+v", got, query, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("report %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestOSC7501ScannerSplitAcrossChunks(t *testing.T) {
	var s osc7501Scanner
	parts := []string{"\x1b]75", "01;state=do", "ne:app=agy\x1b", "\\"}
	var reports []OSC7501Report
	for _, p := range parts {
		got, q := s.feed([]byte(p))
		if q {
			t.Fatal("unexpected query")
		}
		reports = append(reports, got...)
	}
	if len(reports) != 1 || reports[0].State != "done" || reports[0].App != "agy" {
		t.Fatalf("unexpected reports: %+v", reports)
	}
}

func TestOSC7501ScannerSupportQuery(t *testing.T) {
	var s osc7501Scanner
	got, query := s.feed([]byte("\x1b]7501;?\x1b\\\x1b[c"))
	if !query || len(got) != 0 {
		t.Fatalf("got %+v query=%v, want query=true and 0 reports", got, query)
	}
}

func TestOSC7501ScannerRejectsInvalid(t *testing.T) {
	var s osc7501Scanner
	for _, bad := range []string{
		"state=nap",               // unknown state
		"app=x",                   // missing state
		"state=done:msg=!!!",      // bad base64
		"state=done:msg=Z29vZAo=", // control char (\n)
		"state=working:id=sub/1",  // non-root record
	} {
		if got, _ := s.feed([]byte("\x1b]7501;" + bad + "\x07")); len(got) != 0 {
			t.Errorf("%q produced unexpected report %+v", bad, got)
		}
	}
}
