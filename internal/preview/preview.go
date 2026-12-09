package preview

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/motionscript/internal/assets"
	"github.com/egoist/motionscript/internal/runtime"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Options configures the native interactive preview window.
type Options struct {
	EntryPath string
	Overrides runtime.Overrides
	Watch     bool
}

type previewState struct {
	opts      Options
	cache     *assets.Cache
	mu        sync.Mutex
	watched   []string
	player    *ui.Signal[*ui.VideoPlayer]
	meta      *ui.Signal[*runtime.Meta]
	errText   *ui.Signal[string]
	looping   *ui.Signal[bool]
	rate      *ui.Signal[float64]
	reloadSeq *ui.Signal[int]
	status    *ui.Signal[string]
}

// Run opens a native mygo preview window with timeline scrubbing, frame stepping,
// keyboard shortcuts, and live hot-reload when files change.
func Run(opts Options) error {
	cache := assets.NewCache()
	prog, err := runtime.CompileProgram(opts.EntryPath, cache)
	if err != nil {
		return fmt.Errorf("%s", runtime.FormatError(err, nil, opts.Overrides.Colorize))
	}
	loaded, err := runtime.LoadComposition(prog, opts.Overrides)
	if err != nil {
		return err
	}
	player, err := render.NewPlayer(loaded.Composition)
	if err != nil {
		return err
	}
	player.SetLoop(true)

	st := &previewState{
		opts:      opts,
		cache:     cache,
		watched:   prog.AllWatchedFiles(),
		player:    ui.NewSignal(player),
		meta:      ui.NewSignal(&loaded.Meta),
		errText:   ui.NewSignal(""),
		looping:   ui.NewSignal(true),
		rate:      ui.NewSignal(1.0),
		reloadSeq: ui.NewSignal(0),
		status:    ui.NewSignal("Ready"),
	}

	// Choose an initial window size matching the video aspect ratio nicely.
	winW, winH := fitWindowSize(loaded.Meta.Width, loaded.Meta.Height)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mygo.App.SetName("MotionScript")
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:  fmt.Sprintf("MotionScript — %s", filepath.Base(opts.EntryPath)),
			Width:  winW,
			Height: winH,
			Content: ui.View(func() {
				st.view()
			}),
		})
		if opts.Watch {
			go st.watchLoop(ctx)
		}
	})

	if err := mygo.App.Run(); err != nil {
		return err
	}
	os.Exit(0)
	return nil
}

func fitWindowSize(w, h int) (int, int) {
	if w <= 0 || h <= 0 {
		return 1080, 720
	}
	maxW, maxH := 1160.0, 760.0
	aspect := float64(w) / float64(h)
	cw := maxW
	ch := cw / aspect
	if ch > maxH-120 {
		ch = maxH - 120
		cw = ch * aspect
	}
	return max(640, int(math.Round(cw+32))), max(480, int(math.Round(ch+128)))
}

func (st *previewState) reload() {
	prog, err := runtime.CompileProgram(st.opts.EntryPath, st.cache)
	if err != nil {
		msg := runtime.FormatError(err, nil, false)
		mygo.RunOnMain(func() {
			st.errText.Set(msg)
			st.status.Set("Compile error")
		})
		return
	}
	loaded, err := runtime.LoadComposition(prog, st.opts.Overrides)
	if err != nil {
		msg := err.Error()
		mygo.RunOnMain(func() {
			st.errText.Set(msg)
			st.status.Set("Load error")
		})
		return
	}

	st.mu.Lock()
	st.watched = prog.AllWatchedFiles()
	st.mu.Unlock()

	newPlayer, err := render.NewPlayer(loaded.Composition)
	if err != nil {
		msg := err.Error()
		mygo.RunOnMain(func() {
			st.errText.Set(msg)
			st.status.Set("Player error")
		})
		return
	}

	mygo.RunOnMain(func() {
		old := st.player.Peek()
		var prevPos time.Duration
		wasPlaying := true
		if old != nil {
			prevPos = old.Position()
			wasPlaying = old.Playing()
		}
		newPlayer.SetLoop(st.looping.Peek())
		newPlayer.SetRate(st.rate.Peek())
		if prevPos > 0 && prevPos < newPlayer.Duration() {
			newPlayer.Seek(prevPos)
		}
		if wasPlaying {
			newPlayer.Play()
		} else {
			newPlayer.Pause()
		}
		st.meta.Set(&loaded.Meta)
		st.errText.Set("")
		st.player.Set(newPlayer)
		st.reloadSeq.Set(st.reloadSeq.Peek() + 1)
		st.status.Set(fmt.Sprintf("Reloaded at %s", time.Now().Format("15:04:05")))
		if old != nil {
			old.Close()
		}
	})
}

func (st *previewState) watchLoop(ctx context.Context) {
	type stamp struct {
		mod time.Time
		sz  int64
	}
	snap := func() map[string]stamp {
		st.mu.Lock()
		paths := append([]string(nil), st.watched...)
		st.mu.Unlock()
		m := make(map[string]stamp, len(paths))
		for _, p := range paths {
			if info, err := os.Stat(p); err == nil {
				m[p] = stamp{mod: info.ModTime(), sz: info.Size()}
			}
		}
		return m
	}
	prev := snap()
	ticker := time.NewTicker(180 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			curr := snap()
			changed := false
			for p, v := range curr {
				if old, ok := prev[p]; !ok || old != v {
					changed = true
					break
				}
			}
			prev = curr
			if changed {
				st.reload()
				prev = snap()
			}
		}
	}
}

func (st *previewState) stepFrames(delta int) {
	p := st.player.Peek()
	m := st.meta.Peek()
	if p == nil || m.FPS <= 0 {
		return
	}
	p.Pause()
	cur := int(math.Round(p.Position().Seconds() * m.FPS))
	next := max(0, min(m.Frames-1, cur+delta))
	p.Seek(time.Duration(float64(next) / m.FPS * float64(time.Second)))
}

func (st *previewState) togglePlay() {
	p := st.player.Peek()
	if p == nil {
		return
	}
	if p.Playing() {
		p.Pause()
	} else {
		p.Play()
	}
}

func (st *previewState) cycleRate() {
	rates := []float64{0.5, 1.0, 1.5, 2.0}
	cur := st.rate.Peek()
	next := rates[0]
	for i, r := range rates {
		if math.Abs(r-cur) < 0.01 {
			next = rates[(i+1)%len(rates)]
			break
		}
	}
	st.rate.Set(next)
	if p := st.player.Peek(); p != nil {
		p.SetRate(next)
	}
}

func (st *previewState) view() {
	muted := s.Hex("#94a3b8")
	surface := s.Hex("#111827")
	border := s.Hex("#1f2937")

	root := ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.Hex("#090d16")),
		s.Padding(16),
		s.Gap(12),
	)
	root.OnShortcut(0, ui.KeySpace, st.togglePlay)
	root.OnShortcut(0, ui.KeyLeft, func() { st.stepFrames(-1) })
	root.OnShortcut(0, ui.KeyRight, func() { st.stepFrames(1) })
	root.OnShortcut(ui.Shift, ui.KeyLeft, func() { st.stepFrames(-10) })
	root.OnShortcut(ui.Shift, ui.KeyRight, func() { st.stepFrames(10) })
	root.OnShortcut(0, ui.KeyR, func() { go st.reload() })

	root.Children(func() {
		// Top info bar
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(func() string {
				m := st.meta.Get()
				return fmt.Sprintf("%s  •  %dx%d @ %g fps  •  %d frames (%.2fs)",
					filepath.Base(m.EntryPath), m.Width, m.Height, m.FPS, m.Frames, m.DurationSec)
			}).Style(s.FontSize(13), s.TextColor(muted), s.FontFeatures("tnum"))
			ui.Spacer()
			ui.Text(st.status.Get).Style(s.FontSize(12), s.TextColor(s.Hex("#38bdf8")))
		})

		// Video stage + error overlay
		ui.ZStack().Style(
			s.Grow(1),
			s.Width(s.Fill),
			s.Radius(12),
			s.Background(s.Hex("#020617")),
			s.BorderWidth(1),
			s.BorderColor(border),
			s.Overflow(s.Clip),
		).Children(func() {
			ui.DynamicOn(st.reloadSeq.Get, func(_ int) {
				p := st.player.Peek()
				if p != nil {
					ui.Video(p).Style(s.Width(s.Fill), s.Height(s.Fill))
				}
			})

			ui.Show(func() bool { return st.errText.Get() != "" }, func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Height(s.Fill),
					s.Background(s.RGBA(15, 23, 42, 0.92)),
					s.Padding(28),
					s.Gap(12),
					s.Justify(s.Center),
				).Children(func() {
					ui.Text("Hot Reload Error").Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(s.Hex("#f87171")))
					ui.Text(st.errText.Get).Style(
						s.Font("Menlo, SF Mono, Consolas, monospace"),
						s.FontSize(13),
						s.TextColor(s.Hex("#fecaca")),
					)
				})
			})
		})

		// Transport controls bar
		ui.DynamicOn(st.reloadSeq.Get, func(_ int) {
			p := st.player.Peek()
			m := st.meta.Peek()
			if p == nil {
				return
			}
			initPos := ui.Untrack(func() float64 { return p.Position().Seconds() })
			dur := max(0.001, ui.Untrack(func() float64 { return p.Duration().Seconds() }))
			seek := ui.NewSignal(initPos)

			ui.Watch(func() float64 { return p.Position().Seconds() }, func(v, _ float64) {
				seek.Set(v)
			})
			ui.Watch(seek.Get, func(v, _ float64) {
				if math.Abs(v-p.Position().Seconds()) > 0.08 {
					p.Seek(time.Duration(v * float64(time.Second)))
				}
			})

			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Gap(10),
				s.Padding(10, 14),
				s.Radius(12),
				s.Background(surface),
				s.BorderWidth(1),
				s.BorderColor(border),
			).Children(func() {
				ui.Button(func() string {
					if p.IsPlaying() {
						return "Pause"
					}
					return "Play"
				}).Style(s.Width(68)).OnClick(st.togglePlay)

				ui.Button("◀").OnClick(func() { st.stepFrames(-1) })
				ui.Button("▶").OnClick(func() { st.stepFrames(1) })

				ui.Slider(seek, 0, dur).Label("Timeline").Style(s.Grow(1))

				ui.Text(func() string {
					pos := p.Position().Seconds()
					idx := min(m.Frames-1, max(0, int(math.Round(pos*m.FPS))))
					return fmt.Sprintf("%05.2fs · %d/%d", pos, idx, m.Frames)
				}).Style(s.Width(130), s.TextAlign(s.End), s.FontSize(13), s.TextColor(muted), s.FontFeatures("tnum"))

				ui.Button(func() string {
					return fmt.Sprintf("%gx", st.rate.Get())
				}).Style(s.Width(48)).OnClick(st.cycleRate)

				ui.Button(func() string {
					if st.looping.Get() {
						return "Loop: On"
					}
					return "Loop: Off"
				}).Style(s.Width(82)).OnClick(func() {
					next := !st.looping.Peek()
					st.looping.Set(next)
					p.SetLoop(next)
				})

				ui.Button("Reload").OnClick(func() { go st.reload() })
			})
		})
	})
}
