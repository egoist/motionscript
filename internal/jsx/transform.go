package jsx

import (
	"fmt"
	"html"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SyntaxError represents a JSX parsing error with 1-based line and column numbers.
type SyntaxError struct {
	File    string
	Line    int
	Column  int
	Message string
}

func (e *SyntaxError) Error() string {
	if e.File != "" {
		return fmt.Sprintf("%s:%d:%d: SyntaxError: %s", e.File, e.Line, e.Column, e.Message)
	}
	return fmt.Sprintf("%d:%d: SyntaxError: %s", e.Line, e.Column, e.Message)
}

// Transform converts JSX/TSX syntax into plain JS/TS calls to _jsx and _Fragment
// while preserving line numbers 1:1 for accurate stack traces and diagnostics.
// If the source contains any JSX elements or fragments, a hoisted ES module import
// for "motionscript/jsx-runtime" is appended at the very end of the file (preserving all
// existing line and column numbers).
func Transform(filename, src string) (string, error) {
	t := &transformer{
		file:        filename,
		src:         src,
		exprAllowed: true,
	}
	t.out.Grow(len(src) + 128)
	if err := t.scanUntil(0); err != nil {
		return "", err
	}
	if t.usedJSX {
		t.out.WriteString("\nimport { jsx as _jsx, Fragment as _Fragment } from \"motionscript/jsx-runtime\";")
	}
	return t.out.String(), nil
}

type transformer struct {
	file        string
	src         string
	pos         int
	out         strings.Builder
	exprAllowed bool
	afterDot    bool
	usedJSX     bool
}

func (t *transformer) lineCol(offset int) (int, int) {
	line := 1
	col := 1
	if offset > len(t.src) {
		offset = len(t.src)
	}
	for i := 0; i < offset; i++ {
		if t.src[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}

func (t *transformer) errorAt(offset int, format string, args ...any) error {
	line, col := t.lineCol(offset)
	return &SyntaxError{
		File:    t.file,
		Line:    line,
		Column:  col,
		Message: fmt.Sprintf(format, args...),
	}
}

func writeNewlines(b *strings.Builder, s string) {
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			b.WriteByte('\n')
		}
	}
}

// scanUntil scans JS/TS source until EOF (stopChar == 0) or matching closing brace
// (stopChar == '}') at depth 0.
func (t *transformer) scanUntil(stopChar byte) error {
	braceDepth := 0
	for t.pos < len(t.src) {
		ch := t.src[t.pos]

		// Stop condition for embedded JSX expression containers `{ ... }` or template `${ ... }`.
		if stopChar != 0 && ch == stopChar && braceDepth == 0 {
			return nil
		}

		// Whitespace
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			t.out.WriteByte(ch)
			t.pos++
			continue
		}

		// Comments or regex or division
		if ch == '/' {
			if t.pos+1 < len(t.src) && t.src[t.pos+1] == '/' {
				t.scanLineComment()
				continue
			}
			if t.pos+1 < len(t.src) && t.src[t.pos+1] == '*' {
				if err := t.scanBlockComment(); err != nil {
					return err
				}
				continue
			}
			if t.exprAllowed {
				if err := t.scanRegex(); err != nil {
					return err
				}
				t.exprAllowed = false
				continue
			}
			t.out.WriteByte(ch)
			t.pos++
			t.exprAllowed = true
			continue
		}

		// String literals
		if ch == '"' || ch == '\'' {
			if err := t.scanString(ch); err != nil {
				return err
			}
			t.exprAllowed = false
			continue
		}

		// Template literals
		if ch == '`' {
			if err := t.scanTemplate(); err != nil {
				return err
			}
			t.exprAllowed = false
			continue
		}

		// Potential JSX element or fragment
		if ch == '<' && t.exprAllowed && t.looksLikeJSX(t.pos) {
			if err := t.parseJSXElement(&t.out); err != nil {
				return err
			}
			t.exprAllowed = false
			continue
		}

		// Identifiers & keywords
		if isIdentStart(t.src, t.pos) {
			word := t.scanIdentifier()
			t.out.WriteString(word)
			if t.afterDot {
				t.exprAllowed = false
				t.afterDot = false
			} else {
				t.exprAllowed = isExprKeyword(word)
			}
			continue
		}

		// Numeric literals
		if ch >= '0' && ch <= '9' {
			t.scanNumber()
			t.exprAllowed = false
			continue
		}

		// Multi-character operators that affect exprAllowed
		if ch == '=' && t.pos+1 < len(t.src) && t.src[t.pos+1] == '>' {
			t.out.WriteString("=>")
			t.pos += 2
			t.exprAllowed = true
			continue
		}
		if (ch == '+' && t.pos+1 < len(t.src) && t.src[t.pos+1] == '+') ||
			(ch == '-' && t.pos+1 < len(t.src) && t.src[t.pos+1] == '-') {
			t.out.WriteString(t.src[t.pos : t.pos+2])
			t.pos += 2
			// Postfix ++/-- keeps exprAllowed false; prefix keeps it true.
			continue
		}

		// Braces and brackets
		switch ch {
		case '{':
			braceDepth++
			t.out.WriteByte(ch)
			t.pos++
			t.exprAllowed = true
		case '}':
			if braceDepth > 0 {
				braceDepth--
			}
			t.out.WriteByte(ch)
			t.pos++
			t.exprAllowed = true
		case '(', '[', ',', ';', ':', '?', '=', '!', '~', '&', '|', '^', '+', '-', '*', '%', '<', '>':
			t.out.WriteByte(ch)
			t.pos++
			t.exprAllowed = true
		case ')', ']':
			t.out.WriteByte(ch)
			t.pos++
			t.exprAllowed = false
		case '.':
			t.out.WriteByte(ch)
			t.pos++
			t.afterDot = true
			t.exprAllowed = false
		default:
			t.afterDot = false
			t.out.WriteByte(ch)
			t.pos++
		}
	}
	if stopChar != 0 {
		return t.errorAt(t.pos, "unterminated expression, expected '%c'", stopChar)
	}
	return nil
}

func (t *transformer) scanLineComment() {
	start := t.pos
	t.pos += 2
	for t.pos < len(t.src) && t.src[t.pos] != '\n' {
		t.pos++
	}
	t.out.WriteString(t.src[start:t.pos])
}

func (t *transformer) scanBlockComment() error {
	start := t.pos
	t.pos += 2
	for t.pos+1 < len(t.src) {
		if t.src[t.pos] == '*' && t.src[t.pos+1] == '/' {
			t.pos += 2
			t.out.WriteString(t.src[start:t.pos])
			return nil
		}
		t.pos++
	}
	return t.errorAt(start, "unterminated block comment")
}

func (t *transformer) scanString(quote byte) error {
	start := t.pos
	t.pos++
	for t.pos < len(t.src) {
		ch := t.src[t.pos]
		if ch == '\\' {
			t.pos += 2
			continue
		}
		if ch == quote {
			t.pos++
			t.out.WriteString(t.src[start:t.pos])
			return nil
		}
		if ch == '\n' {
			return t.errorAt(start, "unterminated string literal")
		}
		t.pos++
	}
	return t.errorAt(start, "unterminated string literal")
}

func (t *transformer) scanRegex() error {
	start := t.pos
	t.pos++ // skip '/'
	inClass := false
	for t.pos < len(t.src) {
		ch := t.src[t.pos]
		if ch == '\\' {
			t.pos += 2
			continue
		}
		if ch == '[' {
			inClass = true
		} else if ch == ']' {
			inClass = false
		} else if ch == '/' && !inClass {
			t.pos++
			for t.pos < len(t.src) && isASCIIAlpha(t.src[t.pos]) {
				t.pos++
			}
			t.out.WriteString(t.src[start:t.pos])
			return nil
		} else if ch == '\n' {
			return t.errorAt(start, "unterminated regular expression literal")
		}
		t.pos++
	}
	return t.errorAt(start, "unterminated regular expression literal")
}

func (t *transformer) scanTemplate() error {
	start := t.pos
	t.out.WriteByte('`')
	t.pos++
	for t.pos < len(t.src) {
		ch := t.src[t.pos]
		if ch == '\\' {
			if t.pos+1 < len(t.src) {
				t.out.WriteString(t.src[t.pos : t.pos+2])
				t.pos += 2
				continue
			}
			return t.errorAt(start, "unterminated template literal")
		}
		if ch == '`' {
			t.out.WriteByte('`')
			t.pos++
			return nil
		}
		if ch == '$' && t.pos+1 < len(t.src) && t.src[t.pos+1] == '{' {
			t.out.WriteString("${")
			t.pos += 2
			saved := t.exprAllowed
			t.exprAllowed = true
			if err := t.scanUntil('}'); err != nil {
				return err
			}
			t.exprAllowed = saved
			t.out.WriteByte('}')
			t.pos++
			continue
		}
		t.out.WriteByte(ch)
		t.pos++
	}
	return t.errorAt(start, "unterminated template literal")
}

func (t *transformer) scanIdentifier() string {
	start := t.pos
	_, size := utf8.DecodeRuneInString(t.src[t.pos:])
	t.pos += size
	for t.pos < len(t.src) && isIdentPart(t.src, t.pos) {
		_, size = utf8.DecodeRuneInString(t.src[t.pos:])
		t.pos += size
	}
	return t.src[start:t.pos]
}

func (t *transformer) scanNumber() {
	start := t.pos
	for t.pos < len(t.src) {
		ch := t.src[t.pos]
		if (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' || ch == '.' {
			t.pos++
			continue
		}
		if (ch == '+' || ch == '-') && t.pos > start && (t.src[t.pos-1] == 'e' || t.src[t.pos-1] == 'E') {
			t.pos++
			continue
		}
		break
	}
	t.out.WriteString(t.src[start:t.pos])
}

// looksLikeJSX inspects the source starting at '<' (when exprAllowed is true)
// to distinguish JSX elements/fragments from TypeScript generic arrow functions
// such as `<T,>(x: T) => ...` or `<T extends Foo>(x: T) => ...`.
func (t *transformer) looksLikeJSX(pos int) bool {
	i := pos + 1
	if i >= len(t.src) {
		return false
	}
	// Fragment: `<>` or `<  >`
	j := skipSpacesNoNewline(t.src, i)
	if j < len(t.src) && t.src[j] == '>' {
		return true
	}
	// Must start with identifier
	if !isIdentStart(t.src, i) {
		return false
	}
	// Read identifier
	end := i
	for end < len(t.src) && isIdentPart(t.src, end) {
		_, sz := utf8.DecodeRuneInString(t.src[end:])
		end += sz
	}
	after := skipWSAndComments(t.src, end)
	if after >= len(t.src) {
		return false
	}
	next := t.src[after]
	// `<T,>` -> TypeScript generic arrow function, not JSX.
	if next == ',' {
		return false
	}
	// `<T extends ...>` -> TypeScript generic constraint (unless `extends=` JSX prop).
	if strings.HasPrefix(t.src[after:], "extends") {
		afterExt := after + len("extends")
		if afterExt < len(t.src) && !isIdentPart(t.src, afterExt) {
			afterExtWS := skipWSAndComments(t.src, afterExt)
			if afterExtWS < len(t.src) && t.src[afterExtWS] != '=' && t.src[afterExtWS] != '>' && t.src[afterExtWS] != '/' {
				return false
			}
		}
	}
	// `<T = Default>` -> TypeScript generic default type (Wait: JSX prop is `<Box x=...>`, NEVER `<Box = ...>`!).
	if next == '=' {
		return false
	}
	// Valid characters immediately following a JSX tag name:
	// `.` (member expr), `:` (namespace), `/`, `>`, whitespace, or `{` (spread prop? only after ws).
	if next == '.' || next == '/' || next == '>' || isIdentStart(t.src, after) || next == '{' {
		return true
	}
	return false
}

func skipSpacesNoNewline(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func skipWSAndComments(s string, i int) int {
	for i < len(s) {
		if s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n' {
			i++
			continue
		}
		if i+1 < len(s) && s[i] == '/' && s[i+1] == '/' {
			i += 2
			for i < len(s) && s[i] != '\n' {
				i++
			}
			continue
		}
		if i+1 < len(s) && s[i] == '/' && s[i+1] == '*' {
			i += 2
			for i+1 < len(s) && !(s[i] == '*' && s[i+1] == '/') {
				i++
			}
			if i+1 < len(s) {
				i += 2
			}
			continue
		}
		break
	}
	return i
}

type jsxProp struct {
	spread bool
	name   string
	value  string // already transformed JS expression
	leadNL string // newlines preceding this prop
}

type jsxChild struct {
	expr    string // empty if comment/whitespace-only
	trailNL string // preserved newlines
}

func (t *transformer) parseJSXElement(dst *strings.Builder) error {
	startPos := t.pos
	t.usedJSX = true
	t.pos++ // consume '<'

	// Check fragment `<>`
	wsStart := t.pos
	for t.pos < len(t.src) && (t.src[t.pos] == ' ' || t.src[t.pos] == '\t' || t.src[t.pos] == '\r' || t.src[t.pos] == '\n') {
		t.pos++
	}
	if t.pos < len(t.src) && t.src[t.pos] == '>' {
		fragOpenNL := extractNewlines(t.src[wsStart:t.pos])
		t.pos++ // consume '>'
		children, closeNL, err := t.parseJSXChildren("", startPos)
		if err != nil {
			return err
		}
		emitJSXCall(dst, "_Fragment", fragOpenNL, nil, children, closeNL)
		return nil
	}

	// Element tag name (e.g. `Box`, `ui.Box`, `div`)
	t.pos = wsStart
	tagName, err := t.parseJSXTagName()
	if err != nil {
		return err
	}

	// Parse attributes until `>` or `/>`
	var props []jsxProp
	var selfClosing bool
	var endTagNL string

	for {
		wsBegin := t.pos
		t.skipJSXWSAndComments()
		nl := extractNewlines(t.src[wsBegin:t.pos])

		if t.pos >= len(t.src) {
			return t.errorAt(startPos, "unterminated JSX opening tag <%s>", tagName)
		}
		if t.src[t.pos] == '/' && t.pos+1 < len(t.src) && t.src[t.pos+1] == '>' {
			endTagNL = nl
			t.pos += 2
			selfClosing = true
			break
		}
		if t.src[t.pos] == '>' {
			endTagNL = nl
			t.pos++
			break
		}

		// Spread attribute: `{...expr}`
		if t.src[t.pos] == '{' {
			spreadPos := t.pos
			t.pos++ // consume '{'
			t.skipJSXWSAndComments()
			if !strings.HasPrefix(t.src[t.pos:], "...") {
				return t.errorAt(spreadPos, "expected spread attribute {...expr} in JSX tag <%s>", tagName)
			}
			t.pos += 3
			expr, err := t.parseEmbeddedExpr()
			if err != nil {
				return err
			}
			props = append(props, jsxProp{spread: true, value: expr, leadNL: nl})
			continue
		}

		// Named attribute
		attrName, err := t.parseJSXAttrName()
		if err != nil {
			return err
		}
		wsAfterName := t.pos
		t.skipJSXWSAndComments()
		nlAfterName := extractNewlines(t.src[wsAfterName:t.pos])

		if t.pos < len(t.src) && t.src[t.pos] == '=' {
			t.pos++ // consume '='
			wsAfterEq := t.pos
			t.skipJSXWSAndComments()
			nlAfterEq := extractNewlines(t.src[wsAfterEq:t.pos])

			val, err := t.parseJSXAttrValue()
			if err != nil {
				return err
			}
			props = append(props, jsxProp{
				name:   attrName,
				value:  nlAfterName + nlAfterEq + val,
				leadNL: nl,
			})
		} else {
			// Boolean shorthand prop `<Switch checked />`
			props = append(props, jsxProp{
				name:   attrName,
				value:  "true" + nlAfterName,
				leadNL: nl,
			})
		}
	}

	tagExpr := formatTagExpr(tagName)
	if selfClosing {
		emitJSXCall(dst, tagExpr, "", props, nil, endTagNL)
		return nil
	}

	children, closeNL, err := t.parseJSXChildren(tagName, startPos)
	if err != nil {
		return err
	}
	emitJSXCall(dst, tagExpr, endTagNL, props, children, closeNL)
	return nil
}

func emitJSXCall(dst *strings.Builder, tagExpr, openNL string, props []jsxProp, children []jsxChild, closeNL string) {
	dst.WriteString("_jsx(")
	dst.WriteString(tagExpr)
	dst.WriteString(", ")

	hasRealChildren := false
	for _, c := range children {
		if c.expr != "" {
			hasRealChildren = true
			break
		}
	}

	if len(props) == 0 && !hasRealChildren {
		dst.WriteString("null")
		dst.WriteString(openNL)
		for _, c := range children {
			dst.WriteString(c.trailNL)
		}
		dst.WriteString(closeNL)
		dst.WriteByte(')')
		return
	}

	dst.WriteByte('{')
	first := true
	for _, p := range props {
		if !first {
			dst.WriteString(", ")
		}
		first = false
		dst.WriteString(p.leadNL)
		if p.spread {
			dst.WriteString("...")
			dst.WriteString(p.value)
		} else {
			writePropKey(dst, p.name)
			dst.WriteString(": ")
			dst.WriteString(p.value)
		}
	}

	if hasRealChildren {
		if !first {
			dst.WriteString(", ")
		}
		dst.WriteString(openNL)
		dst.WriteString("children: ")

		// Count non-empty children
		realCount := 0
		for _, c := range children {
			if c.expr != "" {
				realCount++
			}
		}

		if realCount == 1 {
			for _, c := range children {
				if c.expr != "" {
					dst.WriteString(c.expr)
				}
				dst.WriteString(c.trailNL)
			}
		} else {
			dst.WriteByte('[')
			emitted := 0
			for _, c := range children {
				if c.expr != "" {
					if emitted > 0 {
						dst.WriteString(", ")
					}
					dst.WriteString(c.expr)
					emitted++
				}
				dst.WriteString(c.trailNL)
			}
			dst.WriteByte(']')
		}
	} else {
		dst.WriteString(openNL)
		for _, c := range children {
			dst.WriteString(c.trailNL)
		}
	}

	dst.WriteString(closeNL)
	dst.WriteString("})")
}

func formatTagExpr(tagName string) string {
	if strings.ContainsRune(tagName, '.') {
		return tagName
	}
	r, _ := utf8.DecodeRuneInString(tagName)
	if unicode.IsLower(r) {
		return strconv.Quote(tagName)
	}
	return tagName
}

func writePropKey(dst *strings.Builder, name string) {
	if strings.ContainsAny(name, "-:") {
		dst.WriteString(strconv.Quote(name))
		return
	}
	dst.WriteString(name)
}

func (t *transformer) parseJSXTagName() (string, error) {
	start := t.pos
	if !isIdentStart(t.src, t.pos) {
		return "", t.errorAt(t.pos, "expected JSX tag name")
	}
	for t.pos < len(t.src) {
		ch := t.src[t.pos]
		if ch == '.' || ch == '-' || ch == ':' {
			t.pos++
			continue
		}
		if isIdentPart(t.src, t.pos) {
			_, sz := utf8.DecodeRuneInString(t.src[t.pos:])
			t.pos += sz
			continue
		}
		break
	}
	return t.src[start:t.pos], nil
}

func (t *transformer) parseJSXAttrName() (string, error) {
	start := t.pos
	if !isIdentStart(t.src, t.pos) {
		return "", t.errorAt(t.pos, "expected JSX attribute name")
	}
	for t.pos < len(t.src) {
		ch := t.src[t.pos]
		if ch == '-' || ch == ':' {
			t.pos++
			continue
		}
		if isIdentPart(t.src, t.pos) {
			_, sz := utf8.DecodeRuneInString(t.src[t.pos:])
			t.pos += sz
			continue
		}
		break
	}
	return t.src[start:t.pos], nil
}

func (t *transformer) parseJSXAttrValue() (string, error) {
	if t.pos >= len(t.src) {
		return "", t.errorAt(t.pos, "expected JSX attribute value")
	}
	ch := t.src[t.pos]
	if ch == '"' || ch == '\'' {
		start := t.pos
		quote := ch
		t.pos++
		for t.pos < len(t.src) && t.src[t.pos] != quote {
			t.pos++
		}
		if t.pos >= len(t.src) {
			return "", t.errorAt(start, "unterminated JSX string attribute")
		}
		raw := t.src[start+1 : t.pos]
		t.pos++ // consume closing quote
		decoded := html.UnescapeString(raw)
		if strings.ContainsRune(raw, '\n') {
			return strconv.Quote(decoded) + extractNewlines(raw), nil
		}
		return strconv.Quote(decoded), nil
	}
	if ch == '{' {
		t.pos++ // consume '{'
		return t.parseEmbeddedExpr()
	}
	if ch == '<' {
		var sub strings.Builder
		if err := t.parseJSXElement(&sub); err != nil {
			return "", err
		}
		return sub.String(), nil
	}
	return "", t.errorAt(t.pos, "unexpected character %q in JSX attribute value", ch)
}

func (t *transformer) parseEmbeddedExpr() (string, error) {
	sub := &transformer{
		file:        t.file,
		src:         t.src,
		pos:         t.pos,
		exprAllowed: true,
	}
	if err := sub.scanUntil('}'); err != nil {
		return "", err
	}
	t.pos = sub.pos + 1 // consume '}'
	if sub.usedJSX {
		t.usedJSX = true
	}
	return sub.out.String(), nil
}

func (t *transformer) parseJSXChildren(expectedTag string, openPos int) ([]jsxChild, string, error) {
	var children []jsxChild
	for {
		if t.pos >= len(t.src) {
			if expectedTag == "" {
				return nil, "", t.errorAt(openPos, "unterminated JSX fragment <>")
			}
			return nil, "", t.errorAt(openPos, "unterminated JSX element <%s>", expectedTag)
		}

		ch := t.src[t.pos]
		if ch == '<' {
			// Closing tag `</...>`
			if t.pos+1 < len(t.src) && t.src[t.pos+1] == '/' {
				closeStart := t.pos
				t.pos += 2
				wsStart := t.pos
				t.skipJSXWSAndComments()
				var closeTag string
				if t.pos < len(t.src) && t.src[t.pos] != '>' {
					var err error
					closeTag, err = t.parseJSXTagName()
					if err != nil {
						return nil, "", err
					}
					t.skipJSXWSAndComments()
				}
				if t.pos >= len(t.src) || t.src[t.pos] != '>' {
					return nil, "", t.errorAt(closeStart, "expected '>' in JSX closing tag")
				}
				closeNL := extractNewlines(t.src[wsStart:t.pos])
				t.pos++ // consume '>'
				if closeTag != expectedTag {
					if expectedTag == "" {
						return nil, "", t.errorAt(closeStart, "expected closing fragment </>, got </%s>", closeTag)
					}
					return nil, "", t.errorAt(closeStart, "expected closing tag </%s>, got </%s>", expectedTag, closeTag)
				}
				return children, closeNL, nil
			}

			// Nested JSX element or fragment
			var sub strings.Builder
			if err := t.parseJSXElement(&sub); err != nil {
				return nil, "", err
			}
			children = append(children, jsxChild{expr: sub.String()})
			continue
		}

		if ch == '{' {
			t.pos++ // consume '{'
			expr, err := t.parseEmbeddedExpr()
			if err != nil {
				return nil, "", err
			}
			if isEmptyOrCommentOnly(expr) {
				children = append(children, jsxChild{trailNL: extractNewlines(expr)})
			} else {
				children = append(children, jsxChild{expr: expr})
			}
			continue
		}

		// JSX text node until next `<` or `{`
		textStart := t.pos
		for t.pos < len(t.src) && t.src[t.pos] != '<' && t.src[t.pos] != '{' {
			t.pos++
		}
		rawText := t.src[textStart:t.pos]
		nl := extractNewlines(rawText)
		cleaned := cleanJSXText(rawText)
		if cleaned != "" {
			children = append(children, jsxChild{
				expr:    strconv.Quote(html.UnescapeString(cleaned)),
				trailNL: nl,
			})
		} else if nl != "" {
			children = append(children, jsxChild{trailNL: nl})
		}
	}
}

func (t *transformer) skipJSXWSAndComments() {
	for t.pos < len(t.src) {
		ch := t.src[t.pos]
		if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' {
			t.pos++
			continue
		}
		if t.pos+1 < len(t.src) && ch == '/' && t.src[t.pos+1] == '/' {
			t.pos += 2
			for t.pos < len(t.src) && t.src[t.pos] != '\n' {
				t.pos++
			}
			continue
		}
		if t.pos+1 < len(t.src) && ch == '/' && t.src[t.pos+1] == '*' {
			t.pos += 2
			for t.pos+1 < len(t.src) && !(t.src[t.pos] == '*' && t.src[t.pos+1] == '/') {
				t.pos++
			}
			if t.pos+1 < len(t.src) {
				t.pos += 2
			}
			continue
		}
		break
	}
}

// cleanJSXText implements the standard JSX text whitespace normalization rules:
// single-line text preserves interior/edge spaces; multi-line text trims leading/trailing
// indentation on interior lines and drops empty leading/trailing lines.
func cleanJSXText(raw string) string {
	if !strings.ContainsAny(raw, "\r\n") {
		return raw
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	lastNonEmpty := -1
	for i := range lines {
		line := lines[i]
		if i > 0 {
			line = strings.TrimLeft(line, " \t")
		}
		if i < len(lines)-1 {
			line = strings.TrimRight(line, " \t")
		}
		lines[i] = line
		if line != "" {
			lastNonEmpty = i
		}
	}
	if lastNonEmpty == -1 {
		return ""
	}
	var b strings.Builder
	for i := 0; i <= lastNonEmpty; i++ {
		if lines[i] == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(lines[i])
	}
	return b.String()
}

func isEmptyOrCommentOnly(s string) bool {
	i := skipWSAndComments(s, 0)
	return i >= len(s)
}

func extractNewlines(s string) string {
	n := strings.Count(s, "\n")
	if n == 0 {
		return ""
	}
	return strings.Repeat("\n", n)
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isIdentStart(s string, pos int) bool {
	if pos >= len(s) {
		return false
	}
	b := s[pos]
	if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b == '$' {
		return true
	}
	if b >= 0x80 {
		r, _ := utf8.DecodeRuneInString(s[pos:])
		return unicode.IsLetter(r)
	}
	return false
}

func isIdentPart(s string, pos int) bool {
	if pos >= len(s) {
		return false
	}
	b := s[pos]
	if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '$' {
		return true
	}
	if b >= 0x80 {
		r, _ := utf8.DecodeRuneInString(s[pos:])
		return unicode.IsLetter(r) || unicode.IsDigit(r)
	}
	return false
}

func isExprKeyword(w string) bool {
	switch w {
	case "return", "throw", "case", "default", "in", "instanceof", "of",
		"typeof", "void", "delete", "new", "yield", "await", "export", "do", "else":
		return true
	default:
		return false
	}
}
