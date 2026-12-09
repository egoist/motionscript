package runtime

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"testing"
	"time"

	"github.com/egoist/motionscript/internal/assets"
	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func makeRawMyGoComp() render.Composition {
	const rate = 48000
	pcm := make([]float32, rate*55/100)
	for i := range pcm {
		t := float64(i) / rate
		env := math.Exp(-7*t) * min(t/0.004, 1)
		pcm[i] = float32(0.28 * env * (math.Sin(2*math.Pi*440*t) + 0.4*math.Sin(2*math.Pi*880*t)))
	}
	pluck := render.SoundOf(rate, 1, pcm)

	accent := s.Hex("#22d3ee")
	ink := s.Hex("#0b1120")
	muted := s.Hex("#94a3b8")
	centered := s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center))
	card := s.Of(s.Width(460), s.Padding(28), s.Gap(18), s.Radius(24), s.Background(s.Hex("#111827")),
		s.BorderWidth(1), s.BorderColor(s.Hex("#1f2937")), s.Shadow(s.BoxShadow{Y: 24, Blur: 60, Color: s.RGBA(0, 0, 0, 0.55)}))
	chip := s.Of(s.FontSize(22), s.TextColor(accent), s.Padding(10, 20), s.Radius(14), s.Background(s.RGBA(34, 211, 238, 0.12)))

	return render.Composition{
		Width: 1920, Height: 1080, FPS: 30, Frames: 180, Scale: 2,
		Dark: true, Background: ink,
		View: func(f render.Frame) {
			f.Sequence(0, 72, func(f render.Frame) {
				f.Audio(pluck, render.AudioOptions{Volume: 0.7})
				sub := f.Shift(10, 0)
				ui.Column().Style(s.Dynamic(func() s.Attr {
					return s.Of(centered, s.Gap(16), s.Opacity(float32(f.Interpolate([]float64{56, 71}, []float64{1, 0}, render.Interpolation{Easing: ui.EaseInOut}))))
				})).Children(func() {
					ui.Text("MotionScript").Style(s.Dynamic(func() s.Attr {
						in := f.Spring(ui.Bouncy.Spring)
						return s.Of(s.FontSize(108), s.FontWeight(s.Bold), s.LetterSpacing(-3),
							s.Scale(float32(0.68+0.32*in)), s.Opacity(float32(min(in*1.5, 1))))
					}))
					ui.Text("Programmatic video in TypeScript — rendered natively on GPU").Style(s.Dynamic(func() s.Attr {
						return s.Of(s.FontSize(24), s.TextColor(muted),
							s.Opacity(float32(sub.Interpolate([]float64{0, 14}, []float64{0, 1}))),
							s.Y(float32(sub.Interpolate([]float64{0, 14}, []float64{20, 0}, render.Interpolation{Easing: ui.EaseOut}))))
					}))
				})
			})
			f.Sequence(58, 74, func(f render.Frame) {
				f.Audio(pluck, render.AudioOptions{Volume: 0.6})
				on := ui.NewSignal(false)
				level := ui.NewSignal(0.15)
				ui.Watch(func() bool { return f.Index() >= 26 }, func(v, _ bool) { on.Set(v) })
				ui.Watch(func() float64 {
					return f.Interpolate([]float64{8, 48}, []float64{0.15, 0.92}, render.Interpolation{Easing: ui.EaseInOut})
				}, func(v, _ float64) { level.Set(v) })
				ui.Column().Style(s.Dynamic(func() s.Attr {
					return s.Of(centered, s.Opacity(float32(f.Interpolate([]float64{58, 73}, []float64{1, 0}, render.Interpolation{Easing: ui.EaseInOut}))))
				})).Children(func() {
					ui.Column().Style(s.Dynamic(func() s.Attr {
						rise := f.Spring(ui.Snappy.Spring)
						return s.Of(card, s.Y(float32(72*(1-rise))), s.Opacity(float32(min(rise*2, 1))))
					})).Children(func() {
						ui.Row().Style(s.Align(s.Center)).Children(func() {
							ui.Text("Export Video").Style(s.FontSize(24), s.FontWeight(s.Bold))
							ui.Spacer()
							ui.Switch(on, "Hardware GPU")
						})
						ui.Text(func() string { return fmt.Sprintf("Quality %.0f%%", level.Get()*100) }).Style(s.FontSize(14), s.TextColor(muted))
						ui.Slider(level, 0, 1)
						ui.ProgressBar(func() float64 { return f.Interpolate([]float64{16, 66}, []float64{0, 1}) })
						ui.Row().Style(s.Gap(10)).Children(func() {
							ui.Badge(func() string { return fmt.Sprintf("frame %d", f.Index()) })
							ui.Spacer()
							ui.Button("Cancel")
							ui.PrimaryButton("Render")
						})
					})
				})
			})
			f.Sequence(120, 0, func(f render.Frame) {
				f.Audio(pluck, render.AudioOptions{Volume: 0.75})
				ui.Column().Style(centered, s.Gap(24)).Children(func() {
					ui.Text("Drawn on the GPU").Style(s.Dynamic(func() s.Attr {
						return s.Of(s.FontSize(54), s.FontWeight(s.Bold), s.Opacity(float32(f.Interpolate([]float64{0, 14}, []float64{0, 1}))))
					}))
					ui.Row().Style(s.Gap(14)).Children(func() {
						for i, name := range []string{"Metal", "Direct3D 11", "Vulkan", "CPU"} {
							g := f.Shift(8+5*i, 0)
							ui.Text(name).Style(s.Dynamic(func() s.Attr {
								st := g.Spring(ui.Snappy.Spring)
								return s.Of(chip, s.Opacity(float32(min(st*2, 1))), s.Y(float32(28*(1-st))))
							}))
						}
					})
				})
			})
		},
	}
}

func makeMotionScriptComp(tb testing.TB) *LoadedComposition {
	tb.Helper()
	entry := filepath.Join("..", "..", "examples", "hello.tsx")
	prog, err := CompileProgram(entry, assets.NewCache())
	if err != nil {
		tb.Fatalf("CompileProgram: %v", err)
	}
	loaded, err := LoadComposition(prog, Overrides{})
	if err != nil {
		tb.Fatalf("LoadComposition: %v", err)
	}
	return loaded
}

func TestCompareRawMyGoVsMotionScript(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping perf comparison in -short mode")
	}
	dir := t.TempDir()

	measureVideo := func(name string, comp render.Composition, enc render.Encoder) (time.Duration, uint64, uint64, uint64) {
		goruntime.GC()
		var mBefore, mAfter goruntime.MemStats
		goruntime.ReadMemStats(&mBefore)
		start := time.Now()
		out := filepath.Join(dir, name+".mp4")
		if err := render.Video(context.Background(), comp, out, render.Options{Renderer: render.Auto, Encoder: enc}); err != nil {
			t.Fatalf("%s render.Video: %v", name, err)
		}
		elapsed := time.Since(start)
		goruntime.ReadMemStats(&mAfter)
		totalAlloc := mAfter.TotalAlloc - mBefore.TotalAlloc
		mallocs := mAfter.Mallocs - mBefore.Mallocs
		heapInUse := mAfter.HeapInuse
		t.Logf("%-14s Video(180f 1080p): %8v (%6.1f fps) | TotalAlloc: %6.1f MB | Mallocs: %7d | HeapInuse: %5.1f MB",
			name, elapsed.Round(time.Millisecond), 180.0/elapsed.Seconds(),
			float64(totalAlloc)/(1024*1024), mallocs, float64(heapInUse)/(1024*1024))
		_ = os.Remove(out)
		return elapsed, totalAlloc, mallocs, heapInUse
	}

	// Warmup Metal + encoder once so both measurements are fair
	rawComp := makeRawMyGoComp()
	mosLoaded := makeMotionScriptComp(t)
	warmOut := filepath.Join(dir, "warm.mp4")
	warmComp := rawComp
	warmComp.Frames = 5
	enc := render.System
	if err := render.Video(context.Background(), warmComp, warmOut, render.Options{Renderer: render.Auto, Encoder: enc}); errors.Is(err, errors.ErrUnsupported) {
		if _, lookErr := exec.LookPath("ffmpeg"); lookErr == nil {
			enc = render.FFmpeg
			_ = render.Video(context.Background(), warmComp, warmOut, render.Options{Renderer: render.Auto, Encoder: enc})
		} else {
			t.Skipf("skipping video perf comparison (no system encoder or ffmpeg): %v", err)
		}
	}
	_ = os.Remove(warmOut)

	rawDur, rawAlloc, rawMallocs, _ := measureVideo("raw-mygo", rawComp, enc)
	mosDur, mosAlloc, mosMallocs, _ := measureVideo("motionscript", mosLoaded.Composition, enc)

	t.Logf("Ratio (mos / raw): time=%.2fx, totalAlloc=%.2fx, mallocs=%.2fx",
		float64(mosDur)/float64(rawDur),
		float64(mosAlloc)/float64(rawAlloc),
		float64(mosMallocs)/float64(rawMallocs))
}

func BenchmarkRenderFramesRawMyGo(b *testing.B) {
	comp := makeRawMyGoComp()
	comp.Frames = 60
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := render.Frames(context.Background(), comp, render.Options{Renderer: render.GPU, Workers: 1}, func(_ int, _ *image.RGBA) error {
			return nil
		}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRenderFramesMotionScript(b *testing.B) {
	loaded := makeMotionScriptComp(b)
	loaded.Composition.Frames = 60
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := render.Frames(context.Background(), loaded.Composition, render.Options{Renderer: render.GPU, Workers: 1}, func(_ int, _ *image.RGBA) error {
			return nil
		}); err != nil {
			b.Fatal(err)
		}
	}
}
