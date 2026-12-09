package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/engine"
	"github.com/egoist/motionscript/internal/color"
	"github.com/egoist/mygo/plugins/render"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Overrides lets CLI flags override composition metadata without editing source files.
type Overrides struct {
	ExportName string
	Width      int
	Height     int
	FPS        float64
	Frames     int
	Scale      float32
	Samples    int
	Shutter    float64
	Transparent bool
	PropsJSON  []byte
	ConsoleOut io.Writer
	Colorize   bool
}

// Meta describes the loaded composition metadata (used by `inspect`, `render`, and `preview`).
type Meta struct {
	EntryPath   string        `json:"entry"`
	ExportName  string        `json:"export"`
	Width       int           `json:"width"`
	Height      int           `json:"height"`
	FPS         float64       `json:"fps"`
	Frames      int           `json:"frames"`
	DurationSec float64       `json:"durationSeconds"`
	Scale       float32       `json:"scale"`
	Dark        bool          `json:"dark"`
	Transparent bool          `json:"transparent"`
	Background  string        `json:"background,omitempty"`
	MotionBlur  MotionMeta    `json:"motionBlur,omitempty"`
	Exports     []string      `json:"availableExports,omitempty"`
}

// MotionMeta describes motion blur settings in JSON metadata.
type MotionMeta struct {
	Samples int     `json:"samples"`
	Shutter float64 `json:"shutter"`
}

// LoadedComposition pairs a render.Composition with its metadata and an error trap
// that captures any JS runtime exception occurring on any worker goroutine.
type LoadedComposition struct {
	Meta        Meta
	Composition render.Composition
	Program     *Program

	mu       sync.Mutex
	firstErr error
	cancel   context.CancelCauseFunc
}

// BindContext attaches a cancellable context so any JS runtime error during rendering
// immediately aborts the render and surfaces the formatted JS stack trace.
func (lc *LoadedComposition) BindContext(ctx context.Context) (context.Context, context.CancelFunc) {
	cctx, cancel := context.WithCancelCause(ctx)
	lc.mu.Lock()
	lc.firstErr = nil
	lc.cancel = cancel
	lc.mu.Unlock()
	return cctx, func() { cancel(nil) }
}

// Err returns the first JS runtime error captured during rendering, if any.
func (lc *LoadedComposition) Err() error {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	return lc.firstErr
}

func (lc *LoadedComposition) recordError(err error, rt *moejs.Runtime, colorize bool) {
	if err == nil {
		return
	}
	formatted := errors.New(FormatError(err, rt, colorize))
	lc.mu.Lock()
	if lc.firstErr == nil {
		lc.firstErr = formatted
		if lc.cancel != nil {
			lc.cancel(formatted)
		}
	}
	lc.mu.Unlock()
}

// LoadComposition evaluates the compiled Program to read composition metadata,
// applies CLI overrides, and returns a render.Composition backed by isolated
// per-worker moejs runtimes.
func LoadComposition(prog *Program, ov Overrides) (*LoadedComposition, error) {
	exportName := ov.ExportName
	if exportName == "" {
		exportName = "default"
	}

	// Probe runtime: load the module once to validate exports and read metadata.
	probeRT := newWorkerRuntime(prog, ov.ConsoleOut)
	if err := probeRT.Load(prog.Module); err != nil {
		return nil, errors.New(FormatError(err, probeRT, ov.Colorize))
	}

	// Collect all composition exports for helpful error messages & `inspect`.
	var availExports []string
	for _, name := range prog.Module.Exports() {
		if v, ok := probeRT.Export(name); ok && v.IsObject() {
			if rfn, hasR := v.AsObject().GetOwnDataValue(kRender); hasR && engine.IsCallable(rfn) {
				availExports = append(availExports, name)
			}
		}
	}

	exportVal, ok := probeRT.Export(exportName)
	if !ok || !exportVal.IsObject() {
		if len(availExports) > 0 {
			return nil, fmt.Errorf("export %q not found in %s (available compositions: %s)", exportName, prog.EntryPath, strings.Join(availExports, ", "))
		}
		return nil, fmt.Errorf("export %q not found or is not a video config object in %s", exportName, prog.EntryPath)
	}

	cfg := exportVal.AsObject()
	renderFnVal, ok := cfg.GetOwnDataValue(kRender)
	if !ok || !engine.IsCallable(renderFnVal) {
		return nil, fmt.Errorf("video config %q in %s must have a render(frame) function", exportName, prog.EntryPath)
	}

	// Parse composition metadata with sensible defaults.
	width := 1920
	height := 1080
	fps := 30.0
	scale := float32(1)
	dark := true
	transparent := false
	locale := ""
	var bg style.Color
	bgStr := ""
	var motionBlur render.MotionBlur

	if v, ok := cfg.GetOwnDataValue(kWidth); ok && v.IsNumber() {
		width = int(math.Round(v.AsNumber()))
	}
	if v, ok := cfg.GetOwnDataValue(kHeight); ok && v.IsNumber() {
		height = int(math.Round(v.AsNumber()))
	}
	if v, ok := cfg.GetOwnDataValue(kFPS); ok && v.IsNumber() && v.AsNumber() > 0 {
		fps = v.AsNumber()
	}
	if ov.FPS > 0 {
		fps = ov.FPS
	}

	frames := 0
	if v, ok := cfg.GetOwnDataValue(kFrames); ok && v.IsNumber() {
		frames = int(math.Round(v.AsNumber()))
	} else if v, ok := cfg.GetOwnDataValue(kDuration); ok {
		n, err := parseDurationFrames(v, fps)
		if err != nil {
			return nil, fmt.Errorf("invalid duration in %s: %w", prog.EntryPath, err)
		}
		frames = n
	}
	if frames <= 0 {
		frames = int(math.Round(fps * 5)) // sensible 5s default if omitted
	}

	if v, ok := cfg.GetOwnDataValue(kScale); ok && v.IsNumber() && v.AsNumber() > 0 {
		scale = float32(v.AsNumber())
	}
	if v, ok := cfg.GetOwnDataValue(kDark); ok {
		dark = engine.ToBoolean(v)
	}
	if v, ok := cfg.GetOwnDataValue(kTransparent); ok {
		transparent = engine.ToBoolean(v)
	}
	if v, ok := cfg.GetOwnDataValue(kLocale); ok && v.IsString() {
		locale = v.AsString().GoString()
	}
	if v, ok := cfg.GetOwnDataValue(kBackground); ok && v.IsString() {
		bgStr = v.AsString().GoString()
		c, err := color.Parse(bgStr)
		if err != nil {
			return nil, fmt.Errorf("invalid background color %q: %w", bgStr, err)
		}
		bg = c
	}
	if v, ok := cfg.GetOwnDataValue(kMotionBlur); ok {
		if v.IsNumber() {
			motionBlur.Samples = int(v.AsNumber())
		} else if v.IsObject() {
			mo := v.AsObject()
			if sv, ok := mo.GetOwnDataValue(kSamples); ok && sv.IsNumber() {
				motionBlur.Samples = int(sv.AsNumber())
			}
			if shv, ok := mo.GetOwnDataValue(kShutter); ok && shv.IsNumber() {
				motionBlur.Shutter = shv.AsNumber()
			}
		}
	}

	// Apply CLI overrides
	if ov.Width > 0 {
		width = ov.Width
	}
	if ov.Height > 0 {
		height = ov.Height
	}
	if ov.Frames > 0 {
		frames = ov.Frames
	}
	if ov.Scale > 0 {
		scale = ov.Scale
	}
	if ov.Samples > 0 {
		motionBlur.Samples = ov.Samples
	}
	if ov.Shutter > 0 {
		motionBlur.Shutter = ov.Shutter
	}
	if ov.Transparent {
		transparent = true
	}

	// Validate --props JSON upfront if supplied
	var cliProps map[string]any
	if len(ov.PropsJSON) > 0 {
		if err := json.Unmarshal(ov.PropsJSON, &cliProps); err != nil {
			return nil, fmt.Errorf("invalid --props JSON: %w", err)
		}
	}

	lc := &LoadedComposition{
		Program: prog,
		Meta: Meta{
			EntryPath:   prog.EntryPath,
			ExportName:  exportName,
			Width:       width,
			Height:      height,
			FPS:         fps,
			Frames:      frames,
			DurationSec: float64(frames) / fps,
			Scale:       scale,
			Dark:        dark,
			Transparent: transparent,
			Background:  bgStr,
			MotionBlur: MotionMeta{
				Samples: motionBlur.Samples,
				Shutter: motionBlur.Shutter,
			},
			Exports: availExports,
		},
	}

	lc.Composition = render.Composition{
		Width:       width,
		Height:      height,
		FPS:         fps,
		Frames:      frames,
		Scale:       scale,
		Background:  bg,
		Transparent: transparent,
		Dark:        dark,
		Locale:      locale,
		MotionBlur:  motionBlur,
		View: func(f render.Frame) {
			// Each render worker (and the soundtrack pass) gets its own lightweight
			// isolated moejs.Runtime (~1.4µs), sharing immutable bytecode & decoded assets!
			workerRT := newWorkerRuntime(prog, ov.ConsoleOut)
			if err := workerRT.Load(prog.Module); err != nil {
				lc.recordError(err, workerRT, ov.Colorize)
				return
			}
			exp, ok := workerRT.Export(exportName)
			if !ok || !exp.IsObject() {
				lc.recordError(fmt.Errorf("export %q missing", exportName), workerRT, ov.Colorize)
				return
			}
			cfgObj := exp.AsObject()
			rfn, ok := cfgObj.GetOwnDataValue(kRender)
			if !ok || !engine.IsCallable(rfn) {
				lc.recordError(fmt.Errorf("export %q missing render function", exportName), workerRT, ov.Colorize)
				return
			}

			r := workerRT.Realm()
			st := newRealmState(r, prog.BaseDir, prog.Assets)
			propsObj := r.NewObject()
			if defVal, ok := cfgObj.GetOwnDataValue(kDefaultProps); ok && defVal.IsObject() {
				do := defVal.AsObject()
				for _, k := range do.OwnEnumerableStringKeys() {
					if v, ok := do.GetOwnDataValue(k); ok {
						propsObj.DefineOwnDataFast(r, k, v, propWEC)
					}
				}
			}
			for k, v := range cliProps {
				propsObj.DefineOwnDataFast(r, engine.InternKey(k), goValueToJS(r, v), propWEC)
			}
			propsVal := engine.ObjectValue(propsObj)

			bridge := &frameBridge{
				r:        r,
				st:       st,
				baseDir:  prog.BaseDir,
				cache:    prog.Assets,
				pixelW:   width,
				pixelH:   height,
				scale:    scale,
				attrsBuf: make([]style.Attr, 0, 64),
				onError: func(err error) {
					lc.recordError(err, workerRT, ov.Colorize)
				},
			}

			ui.DynamicOn(func() float64 { return f.Exact() }, func(_ float64) {
				if lc.Err() != nil {
					return
				}
				ui.Untrack(func() struct{} {
					bridge.hadErr = false
					frameObj := buildFrameObject(st, r, f, width, height, scale)
					res, err := workerRT.CallFunction(rfn, exp, frameObj, propsVal)
					if err != nil {
						lc.recordError(err, workerRT, ov.Colorize)
						return struct{}{}
					}
					bridge.mountValue(res, f)
					return struct{}{}
				})
			})
		},
	}

	return lc, nil
}

func newWorkerRuntime(prog *Program, consoleOut io.Writer) *moejs.Runtime {
	rt := moejs.NewRuntime(moejs.Options{
		Importer: prog.importer,
	})
	installConsole(rt, consoleOut)
	return rt
}

// ParseDurationString converts a frame count ("180") or time duration ("6s", "1500ms", "1m30s")
// into a frame count at fps.
func ParseDurationString(raw string, fps float64) (int, error) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return 0, fmt.Errorf("empty duration")
	}
	if strings.HasSuffix(s, "f") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(s, "f"), 64)
		if err != nil {
			return 0, err
		}
		return int(math.Round(n)), nil
	}
	if strings.HasSuffix(s, "ms") {
		ms, err := strconv.ParseFloat(strings.TrimSuffix(s, "ms"), 64)
		if err != nil {
			return 0, err
		}
		return max(1, int(math.Round((ms/1000.0)*fps))), nil
	}
	if strings.HasSuffix(s, "s") && !strings.Contains(s, "m") {
		sec, err := strconv.ParseFloat(strings.TrimSuffix(s, "s"), 64)
		if err != nil {
			return 0, err
		}
		return max(1, int(math.Round(sec*fps))), nil
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		return int(math.Round(n)), nil
	}
	return 0, fmt.Errorf("invalid duration %q (use frames like 180, or seconds like \"6s\" / \"1500ms\")", raw)
}

func parseDurationFrames(v engine.Value, fps float64) (int, error) {
	if v.IsNumber() {
		return int(math.Round(v.AsNumber())), nil
	}
	if v.IsString() {
		return ParseDurationString(v.AsString().GoString(), fps)
	}
	return 0, fmt.Errorf("duration must be a number of frames or string like \"6s\"")
}
