package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/render"
)

// IsTTY reports whether f is connected to a character device (terminal).
func IsTTY(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

type progressReporter struct {
	w        io.Writer
	isTTY    bool
	quiet    bool
	jsonMode bool
	lastDraw time.Time
	renderer string
}

func newProgressReporter(w io.Writer, isTTY, quiet, jsonMode bool) *progressReporter {
	return &progressReporter{
		w:        w,
		isTTY:    isTTY,
		quiet:    quiet,
		jsonMode: jsonMode,
	}
}

func (pr *progressReporter) Update(p render.Progress) {
	pr.renderer = p.Renderer
	if pr.quiet {
		return
	}
	now := time.Now()
	if p.Done < p.Frames && now.Sub(pr.lastDraw) < 50*time.Millisecond {
		return
	}
	pr.lastDraw = now

	fps := 0.0
	if p.Elapsed > 0 {
		fps = float64(p.Done) / p.Elapsed.Seconds()
	}

	if pr.jsonMode {
		ev := map[string]any{
			"event":     "progress",
			"frame":     p.Frame,
			"done":      p.Done,
			"frames":    p.Frames,
			"fps":       fps,
			"elapsedMs": p.Elapsed.Milliseconds(),
			"renderer":  p.Renderer,
		}
		if b, err := json.Marshal(ev); err == nil {
			fmt.Fprintln(pr.w, string(b))
		}
		return
	}

	pct := 0.0
	if p.Frames > 0 {
		pct = float64(p.Done) / float64(p.Frames)
	}
	etaStr := "--"
	if fps > 0 && p.Done < p.Frames {
		rem := time.Duration(float64(p.Frames-p.Done) / fps * float64(time.Second))
		etaStr = formatShortDur(rem)
	} else if p.Done >= p.Frames {
		etaStr = "0.0s"
	}

	if pr.isTTY {
		const barWidth = 24
		filled := int(pct * barWidth)
		if filled > barWidth {
			filled = barWidth
		}
		bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
		fmt.Fprintf(pr.w, "\r\033[K\033[36m%s\033[0m %3.0f%%  %d/%d  \033[1m%.1f fps\033[0m  eta %s  \033[2m[%s]\033[0m",
			bar, pct*100, p.Done, p.Frames, fps, etaStr, p.Renderer)
	} else {
		fmt.Fprintf(pr.w, "Rendering %d/%d (%.0f%%) %.1f fps [%s]\n", p.Done, p.Frames, pct*100, fps, p.Renderer)
	}
}

func (pr *progressReporter) Finish(outputPath string, elapsed time.Duration, frames int) {
	if pr.quiet {
		return
	}
	var sizeBytes int64
	if info, err := os.Stat(outputPath); err == nil {
		sizeBytes = info.Size()
	}
	avgFPS := 0.0
	if elapsed > 0 && frames > 0 {
		avgFPS = float64(frames) / elapsed.Seconds()
	}
	if pr.jsonMode {
		ev := map[string]any{
			"event":     "done",
			"output":    outputPath,
			"frames":    frames,
			"elapsedMs": elapsed.Milliseconds(),
			"fps":       avgFPS,
			"sizeBytes": sizeBytes,
			"renderer":  pr.renderer,
		}
		if b, err := json.Marshal(ev); err == nil {
			fmt.Fprintln(pr.w, string(b))
		}
		return
	}
	if pr.isTTY {
		fmt.Fprintln(pr.w)
	}
	sizePart := ""
	if sizeBytes > 0 {
		sizePart = " · " + formatBytes(sizeBytes)
	}
	if pr.isTTY {
		fmt.Fprintf(pr.w, "\033[32m✓\033[0m Rendered \033[1m%s\033[0m in %s (%.1f fps%s)\n",
			outputPath, formatShortDur(elapsed), avgFPS, sizePart)
	} else {
		fmt.Fprintf(pr.w, "Rendered %s in %s (%.1f fps%s)\n",
			outputPath, formatShortDur(elapsed), avgFPS, sizePart)
	}
}

func formatShortDur(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.2fs", d.Seconds())
	}
	mins := int(d / time.Minute)
	secs := (d % time.Minute).Seconds()
	return fmt.Sprintf("%dm%04.1fs", mins, secs)
}

func formatBytes(n int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.2f GB", float64(n)/gb)
	case n >= mb:
		return fmt.Sprintf("%.2f MB", float64(n)/mb)
	case n >= kb:
		return fmt.Sprintf("%.1f KB", float64(n)/kb)
	default:
		return fmt.Sprintf("%d B", n)
	}
}
