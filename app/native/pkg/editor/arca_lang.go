package editor

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	mygoeditor "github.com/egoist/mygo/ui/editor"
)

// ArcaLanguage is the syntax definition and stateful line tokenizer for the
// Arca programming language (.arca), aligned with Arca v0.2026.12.
var ArcaLanguage = &mygoeditor.Language{
	Name:        "Arca",
	Extensions:  []string{".arca"},
	LineComment: "//",
	BlockComment: [2]string{
		"/*", "*/",
	},
	Brackets: []mygoeditor.BracketPair{
		{Open: "{", Close: "}"},
		{Open: "(", Close: ")"},
		{Open: "[", Close: "]"},
	},
	AutoClose: []mygoeditor.BracketPair{
		{Open: "{", Close: "}"},
		{Open: "(", Close: ")"},
		{Open: "[", Close: "]"},
		{Open: `"`, Close: `"`},
		{Open: "`", Close: "`"},
		{Open: `'`, Close: `'`},
	},
	IncreaseIndent: regexp.MustCompile(`(\{[^}"']*|\([^)"']*|\[[^\]"']*)$`),
	DecreaseIndent: regexp.MustCompile(`^\s*(\}|\)|\])`),
	Imports:        regexp.MustCompile(`^\s*(import|export\s+import)\b`),
	TabSize:        4,
	HardTabs:       false,
	Tokenizer:      arcaTokenizer{},
}

// LanguageForFile resolves the syntax language for a filename, including custom
// languages like Arca (.arca) before delegating to mygo's built-in registry.
func LanguageForFile(filename string) *mygoeditor.Language {
	if strings.EqualFold(filepath.Ext(filename), ".arca") {
		return ArcaLanguage
	}
	return mygoeditor.LanguageFor(filename)
}

const (
	arcaStateNormal uint64 = 0
	arcaStateBlock  uint64 = 1 // inside /* ... */
	arcaStateBacktk uint64 = 2 // inside ` ... `
)

var arcaKeywords = map[string]bool{
	"fn": true, "let": true, "mut": true, "const": true,
	"struct": true, "enum": true, "extend": true, "interface": true, "implements": true,
	"export": true, "import": true, "extern": true,
	"if": true, "else": true, "while": true, "loop": true, "break": true, "continue": true,
	"return": true, "match": true, "try": true, "catch": true, "throw": true,
	"defer": true, "fail": true, "spawn": true, "test": true,
	"dyn": true, "as": true, "in": true, "type": true,
}

var arcaTypes = map[string]bool{
	"i8": true, "i16": true, "i32": true, "i64": true, "int": true,
	"u8": true, "u16": true, "u32": true, "u64": true,
	"f32": true, "f64": true,
	"bool": true, "char": true, "string": true, "void": true,
	"Option": true, "ref": true, "ptr": true,
}

var arcaConstants = map[string]bool{
	"true": true, "false": true, "none": true, "null": true,
}

var arcaBuiltins = map[string]bool{
	"println": true, "print": true, "assert": true, "panic": true,
}

type arcaTokenizer struct{}

func (arcaTokenizer) Tokenize(line string, state uint64, tokens []mygoeditor.Token) ([]mygoeditor.Token, uint64) {
	n := len(line)
	i := 0

	emit := func(end int, kind mygoeditor.TokenKind) {
		if end > i {
			tokens = append(tokens, mygoeditor.Token{End: end, Kind: kind})
			i = end
		}
	}

	scanString := func(quote byte) {
		start := i
		i++ // opening quote
		segStart := start
		for i < n {
			b := line[i]
			if b == '\\' && i+1 < n {
				if i > segStart {
					tokens = append(tokens, mygoeditor.Token{End: i, Kind: mygoeditor.TokenString})
				}
				tokens = append(tokens, mygoeditor.Token{End: i + 2, Kind: mygoeditor.TokenEscape})
				i += 2
				segStart = i
				continue
			}
			if b == quote {
				i++
				tokens = append(tokens, mygoeditor.Token{End: i, Kind: mygoeditor.TokenString})
				return
			}
			i++
		}
		tokens = append(tokens, mygoeditor.Token{End: n, Kind: mygoeditor.TokenString})
		i = n
	}

	scanBacktick := func(fromInside bool) uint64 {
		segStart := i
		if !fromInside {
			i++ // opening `
		}
		for i < n {
			b := line[i]
			if b == '\\' && i+1 < n {
				if i > segStart {
					tokens = append(tokens, mygoeditor.Token{End: i, Kind: mygoeditor.TokenString})
				}
				tokens = append(tokens, mygoeditor.Token{End: i + 2, Kind: mygoeditor.TokenEscape})
				i += 2
				segStart = i
				continue
			}
			if b == '$' && i+1 < n && line[i+1] == '{' {
				if i > segStart {
					tokens = append(tokens, mygoeditor.Token{End: i, Kind: mygoeditor.TokenString})
				}
				tokens = append(tokens, mygoeditor.Token{End: i + 2, Kind: mygoeditor.TokenEscape})
				i += 2
				depth := 1
				exprStart := i
				for i < n && depth > 0 {
					if line[i] == '{' {
						depth++
					} else if line[i] == '}' {
						depth--
						if depth == 0 {
							if i > exprStart {
								tokens = append(tokens, mygoeditor.Token{End: i, Kind: mygoeditor.TokenVariable})
							}
							tokens = append(tokens, mygoeditor.Token{End: i + 1, Kind: mygoeditor.TokenEscape})
							i++
							segStart = i
							break
						}
					}
					i++
				}
				if depth > 0 {
					if n > exprStart {
						tokens = append(tokens, mygoeditor.Token{End: n, Kind: mygoeditor.TokenVariable})
					}
					i = n
					return arcaStateBacktk
				}
				continue
			}
			if b == '`' {
				i++
				tokens = append(tokens, mygoeditor.Token{End: i, Kind: mygoeditor.TokenString})
				return arcaStateNormal
			}
			i++
		}
		if n > segStart {
			tokens = append(tokens, mygoeditor.Token{End: n, Kind: mygoeditor.TokenString})
		}
		i = n
		return arcaStateBacktk
	}

	if state == arcaStateBacktk {
		state = scanBacktick(true)
	}

	for i < n {
		if state == arcaStateBlock {
			if idx := strings.Index(line[i:], "*/"); idx >= 0 {
				emit(i+idx+2, mygoeditor.TokenComment)
				state = arcaStateNormal
				continue
			}
			emit(n, mygoeditor.TokenComment)
			return tokens, arcaStateBlock
		}

		b := line[i]

		// Whitespace
		if b == ' ' || b == '\t' || b == '\r' {
			j := i + 1
			for j < n && (line[j] == ' ' || line[j] == '\t' || line[j] == '\r') {
				j++
			}
			emit(j, mygoeditor.TokenText)
			continue
		}

		// Line comment
		if b == '/' && i+1 < n && line[i+1] == '/' {
			emit(n, mygoeditor.TokenComment)
			break
		}

		// Block comment
		if b == '/' && i+1 < n && line[i+1] == '*' {
			if idx := strings.Index(line[i+2:], "*/"); idx >= 0 {
				emit(i+2+idx+2, mygoeditor.TokenComment)
				continue
			}
			emit(n, mygoeditor.TokenComment)
			state = arcaStateBlock
			break
		}

		// Strings, chars & template literals
		if b == '"' || b == '\'' {
			scanString(b)
			continue
		}
		if b == '`' {
			state = scanBacktick(false)
			continue
		}

		// Numbers (hex, bin, oct, dec, float, with optional _ separators)
		if b >= '0' && b <= '9' {
			j := i + 1
			if b == '0' && j < n && (line[j] == 'x' || line[j] == 'X' || line[j] == 'b' || line[j] == 'B' || line[j] == 'o' || line[j] == 'O') {
				j++
				for j < n && (isHexDigit(line[j]) || line[j] == '_') {
					j++
				}
			} else {
				for j < n && ((line[j] >= '0' && line[j] <= '9') || line[j] == '_') {
					j++
				}
				if j+1 < n && line[j] == '.' && line[j+1] >= '0' && line[j+1] <= '9' {
					j++
					for j < n && ((line[j] >= '0' && line[j] <= '9') || line[j] == '_') {
						j++
					}
				}
			}
			emit(j, mygoeditor.TokenNumber)
			continue
		}

		// Identifiers, keywords, types, functions, constants
		r, _ := utf8.DecodeRuneInString(line[i:])
		if unicode.IsLetter(r) || b == '_' {
			j := i
			for j < n {
				rj, sz := utf8.DecodeRuneInString(line[j:])
				if !unicode.IsLetter(rj) && !unicode.IsDigit(rj) && rj != '_' {
					break
				}
				j += sz
			}
			ident := line[i:j]
			kind := mygoeditor.TokenVariable
			switch {
			case arcaKeywords[ident]:
				kind = mygoeditor.TokenKeyword
			case arcaTypes[ident]:
				kind = mygoeditor.TokenType
			case arcaConstants[ident]:
				kind = mygoeditor.TokenConstant
			case ident == "self":
				kind = mygoeditor.TokenVariable
			case arcaBuiltins[ident]:
				kind = mygoeditor.TokenFunction
			default:
				// Check if followed by '(' (ignoring spaces) -> function call/declaration
				k := j
				for k < n && (line[k] == ' ' || line[k] == '\t') {
					k++
				}
				if k < n && line[k] == '(' {
					kind = mygoeditor.TokenFunction
				} else if isAllUpperIdent(ident) {
					kind = mygoeditor.TokenConstant
				} else if len(ident) > 0 && ident[0] >= 'A' && ident[0] <= 'Z' {
					kind = mygoeditor.TokenType
				} else if i > 0 && line[i-1] == '.' {
					kind = mygoeditor.TokenProperty
				}
			}
			emit(j, kind)
			continue
		}

		// Two-char operators
		if i+1 < n {
			two := line[i : i+2]
			switch two {
			case "->", "=>", "+=", "-=", "*=", "/=", "==", "!=", "<=", ">=", "&&", "||":
				emit(i+2, mygoeditor.TokenOperator)
				continue
			}
		}

		// Single-char operators vs punctuation
		switch b {
		case '!', '?', '+', '-', '*', '/', '%', '=', '<', '>', '&', '|', '^', '~':
			emit(i+1, mygoeditor.TokenOperator)
		case '(', ')', '{', '}', '[', ']', ',', ':', ';', '.':
			emit(i+1, mygoeditor.TokenPunctuation)
		default:
			_, sz := utf8.DecodeRuneInString(line[i:])
			if sz < 1 {
				sz = 1
			}
			emit(i+sz, mygoeditor.TokenText)
		}
	}

	return tokens, state
}

func isHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func isAllUpperIdent(s string) bool {
	if len(s) < 2 {
		return false
	}
	hasUpper := false
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b >= 'a' && b <= 'z' {
			return false
		}
		if b >= 'A' && b <= 'Z' {
			hasUpper = true
		}
	}
	return hasUpper
}
