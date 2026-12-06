package editor

import (
	"testing"

	mygoeditor "github.com/egoist/mygo/ui/editor"
)

func TestLanguageForFileArca(t *testing.T) {
	lang := LanguageForFile("hash.arca")
	if lang == nil || lang.Name != "Arca" {
		t.Fatalf("expected Arca language for .arca, got %+v", lang)
	}
	goLang := LanguageForFile("main.go")
	if goLang == nil || goLang.Name != "Go" {
		t.Fatalf("expected Go language for .go, got %+v", goLang)
	}
}

func TestArcaTokenizerHighlightsCoreConstructs(t *testing.T) {
	tok := ArcaLanguage.Tokenizer
	if tok == nil {
		t.Fatal("ArcaLanguage.Tokenizer must not be nil")
	}

	lines := []string{
		"// arca-crypto header",
		"export fn sha256_hex(data: string) -> string ! string {",
		"    let mut count: i64 = 100",
		"    let json = `{\"x\":${count}}`",
		"    /* multi",
		"       comment */",
		"    0",
		"}",
	}

	var state uint64
	var all [][]mygoeditor.Token
	for _, ln := range lines {
		var toks []mygoeditor.Token
		toks, state = tok.Tokenize(ln, state, nil)
		all = append(all, toks)
	}
	if state != arcaStateNormal {
		t.Fatalf("expected normal state after closing comment, got %d", state)
	}
	if len(all[0]) != 1 || all[0][0].Kind != mygoeditor.TokenComment {
		t.Fatalf("expected line 0 to be comment, got %+v", all[0])
	}
	hasKind := func(toks []mygoeditor.Token, kind mygoeditor.TokenKind) bool {
		for _, tk := range toks {
			if tk.Kind == kind {
				return true
			}
		}
		return false
	}
	if !hasKind(all[1], mygoeditor.TokenKeyword) || !hasKind(all[1], mygoeditor.TokenFunction) || !hasKind(all[1], mygoeditor.TokenType) || !hasKind(all[1], mygoeditor.TokenOperator) {
		t.Fatalf("expected keyword/function/type/operator on fn signature, got %+v", all[1])
	}
	if !hasKind(all[2], mygoeditor.TokenNumber) || !hasKind(all[2], mygoeditor.TokenType) {
		t.Fatalf("expected number and type on let mut, got %+v", all[2])
	}
	if !hasKind(all[3], mygoeditor.TokenString) || !hasKind(all[3], mygoeditor.TokenEscape) {
		t.Fatalf("expected string and escape interpolation on backtick template, got %+v", all[3])
	}
	if !hasKind(all[4], mygoeditor.TokenComment) {
		t.Fatalf("expected multiline block comment start, got %+v", all[4])
	}
	if len(all[5]) != 1 || all[5][0].Kind != mygoeditor.TokenComment {
		t.Fatalf("expected multiline block comment end, got %+v", all[5])
	}
}
