package cli

import (
	"context"
	"os"
	"time"
)

type fileStamp struct {
	modTime time.Time
	size    int64
	exists  bool
}

func snapshotFiles(paths []string) map[string]fileStamp {
	snap := make(map[string]fileStamp, len(paths))
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil {
			snap[p] = fileStamp{modTime: info.ModTime(), size: info.Size(), exists: true}
		} else {
			snap[p] = fileStamp{exists: false}
		}
	}
	return snap
}

// WatchFiles polls getPaths() every interval and invokes onChange whenever any
// watched file changes mtime, size, or existence. Zero external dependencies.
func WatchFiles(ctx context.Context, interval time.Duration, getPaths func() []string, onChange func(changedPath string)) {
	if interval <= 0 {
		interval = 180 * time.Millisecond
	}
	prev := snapshotFiles(getPaths())
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			paths := getPaths()
			curr := snapshotFiles(paths)
			changed := ""
			for p, st := range curr {
				if old, ok := prev[p]; !ok || old != st {
					changed = p
					break
				}
			}
			prev = curr
			if changed != "" {
				onChange(changed)
			}
		}
	}
}
