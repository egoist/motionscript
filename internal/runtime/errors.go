package runtime

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/MoeForge/moejs"
	"github.com/egoist/motionscript/internal/jsx"
)

// FormatError formats syntax, module resolution, and runtime JS errors with
// human-friendly source code frames and stack traces.
func FormatError(err error, rt *moejs.Runtime, colorize bool) string {
	if err == nil {
		return ""
	}

	var jsxErr *jsx.SyntaxError
	if errors.As(err, &jsxErr) {
		return formatCodeFrame("SyntaxError", jsxErr.File, jsxErr.Line, jsxErr.Column, jsxErr.Message, colorize)
	}

	var synErr *moejs.SyntaxError
	if errors.As(err, &synErr) {
		return formatCodeFrame("SyntaxError", synErr.File, synErr.Line, synErr.Column, synErr.Message, colorize)
	}

	var resErr *moejs.ResolveError
	if errors.As(err, &resErr) {
		msg := fmt.Sprintf("Cannot resolve %q: %v", resErr.Specifier, resErr.Err)
		return formatCodeFrame("ResolveError", resErr.File, resErr.Line, resErr.Column, msg, colorize)
	}

	var exc *moejs.Exception
	if errors.As(err, &exc) {
		var b strings.Builder
		name := exc.Name()
		if name == "" {
			name = "Error"
		}
		msg := exc.Message()
		if msg == "" {
			msg = exc.Error()
		}
		trace := ""
		if rt != nil {
			trace = rt.StackTrace(exc)
		}
		// Try to extract top user source frame (file:line:col) for a code snippet.
		if file, line, col, ok := topUserFrame(trace); ok {
			b.WriteString(formatCodeFrame(name, file, line, col, msg, colorize))
		} else {
			if colorize {
				b.WriteString("\033[1;31m")
				b.WriteString(name)
				b.WriteString("\033[0m: ")
			} else {
				b.WriteString(name)
				b.WriteString(": ")
			}
			b.WriteString(msg)
		}
		if trace != "" {
			lines := strings.Split(strings.TrimSpace(trace), "\n")
			if len(lines) > 1 {
				b.WriteString("\n")
				for _, l := range lines[1:] {
					if colorize {
						b.WriteString("\033[2m")
						b.WriteString(l)
						b.WriteString("\033[0m\n")
					} else {
						b.WriteString(l)
						b.WriteString("\n")
					}
				}
			}
		}
		return strings.TrimRight(b.String(), "\n")
	}

	return err.Error()
}

func formatCodeFrame(kind, file string, line, col int, msg string, colorize bool) string {
	var b strings.Builder
	red := ""
	cyan := ""
	dim := ""
	reset := ""
	if colorize {
		red = "\033[1;31m"
		cyan = "\033[36m"
		dim = "\033[2m"
		reset = "\033[0m"
	}

	fmt.Fprintf(&b, "%s%s%s: %s\n", red, kind, reset, msg)
	if file != "" && line > 0 {
		if col > 0 {
			fmt.Fprintf(&b, "  %s--> %s:%d:%d%s\n", cyan, file, line, col, reset)
		} else {
			fmt.Fprintf(&b, "  %s--> %s:%d%s\n", cyan, file, line, reset)
		}
		if snippet := readCodeSnippet(file, line, col, red, dim, reset); snippet != "" {
			b.WriteString(snippet)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func readCodeSnippet(file string, line, col int, red, dim, reset string) string {
	data, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if line < 1 || line > len(lines) {
		return ""
	}
	start := max(1, line-2)
	end := min(len(lines), line+1)
	gutterWidth := len(strconv.Itoa(end))

	var b strings.Builder
	pad := strings.Repeat(" ", gutterWidth)
	fmt.Fprintf(&b, "  %s%s |%s\n", dim, pad, reset)
	for ln := start; ln <= end; ln++ {
		prefix := "  "
		if ln == line {
			prefix = red + "> " + reset
		}
		text := strings.ReplaceAll(lines[ln-1], "\t", "  ")
		fmt.Fprintf(&b, "%s%s%*d |%s %s\n", prefix, dim, gutterWidth, ln, reset, text)
		if ln == line && col > 0 {
			// Adjust caret offset for tabs expanded to 2 spaces
			caretPos := 0
			origLine := lines[ln-1]
			for i := 0; i < col-1 && i < len(origLine); i++ {
				if origLine[i] == '\t' {
					caretPos += 2
				} else {
					caretPos++
				}
			}
			fmt.Fprintf(&b, "  %s%s |%s %s%s^%s\n", dim, pad, reset, strings.Repeat(" ", caretPos), red, reset)
		}
	}
	return b.String()
}

func topUserFrame(trace string) (file string, line, col int, ok bool) {
	for _, raw := range strings.Split(trace, "\n") {
		l := strings.TrimSpace(raw)
		if !strings.HasPrefix(l, "at ") {
			continue
		}
		loc := l[3:]
		if open := strings.LastIndexByte(loc, '('); open >= 0 && strings.HasSuffix(loc, ")") {
			loc = loc[open+1 : len(loc)-1]
		}
		if strings.HasPrefix(loc, "motionscript") || loc == "<native>" {
			continue
		}
		// Parse file:line:col from right side
		c2 := strings.LastIndexByte(loc, ':')
		if c2 <= 0 {
			continue
		}
		colNum, err := strconv.Atoi(loc[c2+1:])
		if err != nil {
			continue
		}
		rest := loc[:c2]
		c1 := strings.LastIndexByte(rest, ':')
		if c1 <= 0 {
			continue
		}
		lineNum, err := strconv.Atoi(rest[c1+1:])
		if err != nil {
			continue
		}
		f := rest[:c1]
		if _, err := os.Stat(f); err == nil {
			return f, lineNum, colNum, true
		}
	}
	return "", 0, 0, false
}
