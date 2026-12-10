package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/egoist/motionscript/internal/assets"
	"github.com/egoist/motionscript/internal/preview"
	"github.com/egoist/motionscript/internal/runtime"
	"github.com/egoist/motionscript/internal/updater"
	"github.com/egoist/mygo/plugins/render"
	"github.com/egoist/mygo/ui"
)

// Version is overridden via ldflags at release build time.
var Version = "0.1.2"

// Run executes the mos (MotionScript) CLI with args (typically os.Args[1:]).
func Run(args []string) int {
	if len(args) == 0 {
		printUsage(os.Stdout)
		return 0
	}

	cmd := args[0]
	rest := args[1:]

	// Hidden subprocess entrypoint for daily detached update check.
	if cmd == updater.InternalCheckCmd {
		_ = updater.RunBackgroundCheck(context.Background(), updater.Config{})
		return 0
	}

	suppressNotice := cmd == "upgrade" || cmd == "update" || cmd == "skill" || cmd == "help" || cmd == "-h" || cmd == "--help" || hasQuietOrJSONFlag(rest)
	if !suppressNotice {
		updater.MaybeSpawnDailyCheck()
	}

	var err error
	switch cmd {
	case "render", "r":
		err = runRender(rest)
	case "still", "s":
		err = runStill(rest)
	case "frames", "f":
		err = runFrames(rest)
	case "preview", "dev", "p":
		err = runPreview(rest)
	case "inspect", "info":
		err = runInspect(rest)
	case "init":
		err = runInit(rest)
	case "types":
		err = runTypes(rest)
	case "fonts":
		err = runFonts(rest)
	case "skill":
		err = runSkill(rest)
	case "upgrade", "update":
		err = runUpgrade(rest)
	case "version", "-v", "--version":
		fmt.Printf("mos %s\n", Version)
		if !suppressNotice && IsTTY(os.Stderr) {
			if notice := updater.PendingNotice(Version, true); notice != "" {
				fmt.Fprintln(os.Stderr, notice)
			}
		}
		return 0
	case "help", "-h", "--help":
		printUsage(os.Stdout)
		return 0
	default:
		// Convenience: if user runs `mos video.tsx ...`, default to `render`!
		if looksLikeFile(cmd) {
			err = runRender(args)
		} else {
			fmt.Fprintf(os.Stderr, "Unknown command %q\n\n", cmd)
			printUsage(os.Stderr)
			return 2
		}
	}

	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintln(os.Stderr, err.Error())
		return 1
	}
	if !suppressNotice && IsTTY(os.Stderr) {
		if notice := updater.PendingNotice(Version, true); notice != "" {
			fmt.Fprintln(os.Stderr, notice)
		}
	}
	return 0
}

func hasQuietOrJSONFlag(args []string) bool {
	for _, a := range args {
		if a == "--json" || a == "-json" || a == "--quiet" || a == "-quiet" || a == "-q" {
			return true
		}
	}
	return false
}

func looksLikeFile(arg string) bool {
	ext := strings.ToLower(filepath.Ext(arg))
	switch ext {
	case ".tsx", ".ts", ".jsx", ".js", ".mjs":
		return true
	}
	_, err := os.Stat(arg)
	return err == nil
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `mos %s — MotionScript: Zero-dependency programmatic video renderer (moejs + mygo)

Usage:
  mos <command> [options] <entry>

Commands:
  render  <entry>   Render a JS/TS/JSX/TSX composition to MP4/MOV/WebM
  still   <entry>   Render a single frame to PNG or JPEG
  frames  <entry>   Render a sequence of PNG/JPEG images (e.g. frames/%%04d.png)
  preview <entry>   Open native GPU preview window with hot reload
  inspect <entry>   Print composition metadata (dimensions, fps, duration, exports)
  init    [dir]     Scaffold a starter video.tsx, tsconfig.json, and .d.ts types
  types   [dir]     Write/refresh .motionscript/*.d.ts TypeScript definitions
  fonts             List installed system font families
  skill   [-o path] Print agent skill (SKILL.md) for coding agents
  upgrade           Upgrade mos to the latest release (checks daily in background)
  version           Show mos version

Examples:
  mos init my-video
  mos preview video.tsx
  mos render video.tsx -o out.mp4
  mos render video.tsx --codec hevc --fps 60 --props '{"title":"Launch"}'
  mos still video.tsx --frame 45 -o thumb.png
  mos frames video.tsx -o frames/%%04d.png

Run "mos <command> --help" for command-specific options.
`, Version)
}

type commonFlags struct {
	exportName  string
	width       int
	height      int
	fps         float64
	frames      int
	duration    string
	scale       float64
	motionBlur  int
	shutter     float64
	transparent bool
	propsRaw    string
	renderer    string
	workers     int
	quiet       bool
	jsonMode    bool
}

func registerCommonFlags(fs *flag.FlagSet, cf *commonFlags) {
	fs.StringVar(&cf.exportName, "export", "default", "exported composition name")
	fs.IntVar(&cf.width, "width", 0, "override video width in pixels")
	fs.IntVar(&cf.height, "height", 0, "override video height in pixels")
	fs.Float64Var(&cf.fps, "fps", 0, "override frames per second")
	fs.IntVar(&cf.frames, "frames", 0, "override total frame count")
	fs.StringVar(&cf.duration, "duration", "", "override duration (e.g. 6s, 1500ms, 180)")
	fs.Float64Var(&cf.scale, "scale", 0, "override pixel scale factor")
	fs.IntVar(&cf.motionBlur, "motion-blur", 0, "camera motion blur samples (0..64)")
	fs.Float64Var(&cf.shutter, "shutter", 0, "motion blur shutter angle in degrees (default 180)")
	fs.BoolVar(&cf.transparent, "transparent", false, "render with transparent background")
	fs.StringVar(&cf.propsRaw, "props", "", "JSON input props or @file.json")
	fs.StringVar(&cf.renderer, "renderer", "auto", "renderer backend: auto, gpu, or cpu")
	fs.IntVar(&cf.workers, "workers", 0, "parallel render workers (0 = auto)")
	fs.BoolVar(&cf.quiet, "quiet", false, "suppress progress output")
	fs.BoolVar(&cf.quiet, "q", false, "suppress progress output (shorthand)")
	fs.BoolVar(&cf.jsonMode, "json", false, "output machine-readable JSON")
}

func (cf *commonFlags) toOverrides(colorize bool, consoleOut io.Writer) (runtime.Overrides, error) {
	propsBytes, err := loadPropsArg(cf.propsRaw)
	if err != nil {
		return runtime.Overrides{}, err
	}
	ov := runtime.Overrides{
		ExportName:  cf.exportName,
		Width:       cf.width,
		Height:      cf.height,
		FPS:         cf.fps,
		Frames:      cf.frames,
		Scale:       float32(cf.scale),
		Samples:     cf.motionBlur,
		Shutter:     cf.shutter,
		Transparent: cf.transparent,
		PropsJSON:   propsBytes,
		ConsoleOut:  consoleOut,
		Colorize:    colorize,
	}
	if cf.duration != "" && cf.frames == 0 {
		fps := cf.fps
		if fps <= 0 {
			fps = 30
		}
		n, err := runtime.ParseDurationString(cf.duration, fps)
		if err != nil {
			return runtime.Overrides{}, err
		}
		ov.Frames = n
	}
	return ov, nil
}

// parseInterleavedFlags allows flags before OR after positional arguments,
// e.g. `mos render video.tsx -o out.mp4 --fps 60`.
func parseInterleavedFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var flagArgs []string
	var posArgs []string

	// Build a lookup of boolean flags so we know whether a flag takes a value.
	boolFlags := make(map[string]bool)
	fs.VisitAll(func(f *flag.Flag) {
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
			boolFlags[f.Name] = true
		}
	})

	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			posArgs = append(posArgs, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flagArgs = append(flagArgs, a)
			name := strings.TrimLeft(a, "-")
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				continue
			}
			if !boolFlags[name] && i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}
			continue
		}
		posArgs = append(posArgs, a)
	}
	if err := fs.Parse(flagArgs); err != nil {
		return nil, err
	}
	posArgs = append(posArgs, fs.Args()...)
	return posArgs, nil
}

func defaultOutputPath(entry, ext string) string {
	base := filepath.Base(entry)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" {
		stem = "output"
	}
	return stem + ext
}

func runRender(args []string) error {
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	var cf commonFlags
	registerCommonFlags(fs, &cf)

	var (
		output       string
		codecStr     string
		bitrateStr   string
		audioBitStr  string
		encoderStr   string
		ffmpegPath   string
		fromFrame    int
		toFrame      int
		cfr          bool
		watch        bool
	)
	fs.StringVar(&output, "o", "", "output video path (.mp4, .mov, .m4v, .webm)")
	fs.StringVar(&output, "output", "", "output video path (.mp4, .mov, .m4v, .webm)")
	fs.StringVar(&codecStr, "codec", "", "video codec: h264, hevc, prores, prores4444, vp9")
	fs.StringVar(&bitrateStr, "bitrate", "", "video bitrate (e.g. 8M, 5000k)")
	fs.StringVar(&audioBitStr, "audio-bitrate", "", "audio bitrate (e.g. 192k, 320k)")
	fs.StringVar(&encoderStr, "encoder", "", "encoder backend: system (default) or ffmpeg")
	fs.StringVar(&ffmpegPath, "ffmpeg", "", "path to ffmpeg binary (with --encoder ffmpeg)")
	fs.IntVar(&fromFrame, "from", 0, "first frame index to render (inclusive)")
	fs.IntVar(&toFrame, "to", 0, "last frame index to render (exclusive, 0 = end)")
	fs.BoolVar(&cfr, "cfr", false, "force constant frame rate (disable held-frame deduplication)")
	fs.BoolVar(&watch, "watch", false, "re-render automatically when source files change")
	fs.BoolVar(&watch, "w", false, "re-render automatically when source files change (shorthand)")

	pos, err := parseInterleavedFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return fmt.Errorf("missing entry file\nUsage: mos render <entry.tsx> [-o output.mp4]")
	}
	entry := pos[0]
	if output == "" {
		output = defaultOutputPath(entry, ".mp4")
	}

	codec, err := parseCodec(codecStr)
	if err != nil {
		return err
	}
	renderer, err := parseRenderer(cf.renderer)
	if err != nil {
		return err
	}
	encoder, err := parseEncoder(encoderStr)
	if err != nil {
		return err
	}
	bitrate, err := parseBitrate(bitrateStr)
	if err != nil {
		return err
	}
	audioBitrate, err := parseBitrate(audioBitStr)
	if err != nil {
		return err
	}

	isTTY := IsTTY(os.Stderr)
	colorize := isTTY && !cf.jsonMode
	ov, err := cf.toOverrides(colorize, os.Stderr)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cache := assets.NewCache()

	renderOnce := func() (*runtime.Program, error) {
		prog, err := runtime.CompileProgram(entry, cache)
		if err != nil {
			return nil, errors.New(runtime.FormatError(err, nil, colorize))
		}
		// If --duration was specified without --fps, resolve duration against the composition's FPS!
		if cf.duration != "" && cf.frames == 0 && cf.fps == 0 {
			ov.Frames = 0
		}
		loaded, err := runtime.LoadComposition(prog, ov)
		if err != nil {
			return prog, err
		}
		if cf.duration != "" && cf.frames == 0 {
			n, err := runtime.ParseDurationString(cf.duration, loaded.Meta.FPS)
			if err != nil {
				return prog, err
			}
			loaded.Composition.Frames = n
			loaded.Meta.Frames = n
		}

		if dir := filepath.Dir(output); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return prog, err
			}
		}

		progOut := io.Writer(os.Stderr)
		if cf.jsonMode {
			progOut = os.Stdout
		}
		pr := newProgressReporter(progOut, isTTY, cf.quiet, cf.jsonMode)

		rctx, cancel := loaded.BindContext(ctx)
		defer cancel()

		start := time.Now()
		renderOpts := render.Options{
			From:              fromFrame,
			To:                toFrame,
			Renderer:          renderer,
			Workers:           cf.workers,
			Codec:             codec,
			Bitrate:           bitrate,
			AudioBitrate:      audioBitrate,
			Encoder:           encoder,
			FFmpeg:            ffmpegPath,
			ConstantFrameRate: cfr,
			Progress:          pr.Update,
		}
		err = render.Video(rctx, loaded.Composition, output, renderOpts)
		if err != nil && renderer == render.GPU && loaded.Err() == nil && gpuFailed(err) {
			warnGPUFallback(err)
			renderOpts.Renderer = render.CPU
			err = render.Video(rctx, loaded.Composition, output, renderOpts)
		}
		if errors.Is(err, errors.ErrUnsupported) && encoderStr == "" && loaded.Err() == nil {
			if _, lookErr := exec.LookPath("ffmpeg"); lookErr == nil {
				renderOpts.Encoder = render.FFmpeg
				err = render.Video(rctx, loaded.Composition, output, renderOpts)
			}
		}
		if jsErr := loaded.Err(); jsErr != nil {
			if isTTY && !cf.jsonMode {
				fmt.Fprintln(os.Stderr)
			}
			return prog, jsErr
		}
		if err != nil {
			if isTTY && !cf.jsonMode {
				fmt.Fprintln(os.Stderr)
			}
			return prog, err
		}

		totalFrames := loaded.Composition.Frames
		if toFrame > 0 {
			totalFrames = toFrame - fromFrame
		} else if fromFrame > 0 {
			totalFrames -= fromFrame
		}
		pr.Finish(output, time.Since(start), totalFrames)
		return prog, nil
	}

	prog, err := renderOnce()
	if err != nil && !watch {
		return err
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
	}
	if !watch {
		return nil
	}

	fmt.Fprintf(os.Stderr, "Watching for changes... (Ctrl+C to stop)\n")
	getFiles := func() []string {
		if prog != nil {
			return prog.AllWatchedFiles()
		}
		abs, _ := filepath.Abs(entry)
		return []string{abs}
	}
	WatchFiles(ctx, 180*time.Millisecond, getFiles, func(changed string) {
		fmt.Fprintf(os.Stderr, "\nChanged %s — re-rendering...\n", filepath.Base(changed))
		p, rerr := renderOnce()
		if p != nil {
			prog = p
		}
		if rerr != nil {
			fmt.Fprintln(os.Stderr, rerr.Error())
		}
	})
	return nil
}

func runStill(args []string) error {
	fs := flag.NewFlagSet("still", flag.ContinueOnError)
	var cf commonFlags
	registerCommonFlags(fs, &cf)

	var (
		output   string
		frameIdx int
		quality  int
	)
	fs.StringVar(&output, "o", "", "output image path (.png, .jpg, .jpeg)")
	fs.StringVar(&output, "output", "", "output image path (.png, .jpg, .jpeg)")
	fs.IntVar(&frameIdx, "frame", 0, "frame index to capture")
	fs.IntVar(&quality, "quality", 90, "JPEG quality (1..100)")

	pos, err := parseInterleavedFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return fmt.Errorf("missing entry file\nUsage: mos still <entry.tsx> [--frame 0] [-o frame.png]")
	}
	entry := pos[0]
	if output == "" {
		output = defaultOutputPath(entry, ".png")
	}

	renderer, err := parseRenderer(cf.renderer)
	if err != nil {
		return err
	}

	isTTY := IsTTY(os.Stderr)
	colorize := isTTY && !cf.jsonMode
	ov, err := cf.toOverrides(colorize, os.Stderr)
	if err != nil {
		return err
	}

	prog, err := runtime.CompileProgram(entry, assets.NewCache())
	if err != nil {
		return errors.New(runtime.FormatError(err, nil, colorize))
	}
	loaded, err := runtime.LoadComposition(prog, ov)
	if err != nil {
		return err
	}

	start := time.Now()
	stillOpts := render.Options{
		Renderer: renderer,
		Workers:  1,
	}
	img, err := render.Still(loaded.Composition, frameIdx, stillOpts)
	if err != nil && renderer == render.GPU && loaded.Err() == nil && gpuFailed(err) {
		warnGPUFallback(err)
		stillOpts.Renderer = render.CPU
		img, err = render.Still(loaded.Composition, frameIdx, stillOpts)
	}
	if jsErr := loaded.Err(); jsErr != nil {
		return jsErr
	}
	if err != nil {
		return err
	}

	if dir := filepath.Dir(output); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	f, err := os.Create(output)
	if err != nil {
		return err
	}
	defer f.Close()

	ext := strings.ToLower(filepath.Ext(output))
	if ext == ".jpg" || ext == ".jpeg" {
		err = jpeg.Encode(f, img, &jpeg.Options{Quality: max(1, min(100, quality))})
	} else {
		err = png.Encode(f, img)
	}
	if err != nil {
		return err
	}

	if !cf.quiet {
		elapsed := time.Since(start)
		if cf.jsonMode {
			b, _ := json.Marshal(map[string]any{
				"event":     "done",
				"output":    output,
				"frame":     frameIdx,
				"width":     img.Bounds().Dx(),
				"height":    img.Bounds().Dy(),
				"elapsedMs": elapsed.Milliseconds(),
			})
			fmt.Println(string(b))
		} else {
			fmt.Fprintf(os.Stderr, "Rendered frame %d -> %s (%dx%d) in %s\n",
				frameIdx, output, img.Bounds().Dx(), img.Bounds().Dy(), formatShortDur(elapsed))
		}
	}
	return nil
}

func runFrames(args []string) error {
	fs := flag.NewFlagSet("frames", flag.ContinueOnError)
	var cf commonFlags
	registerCommonFlags(fs, &cf)

	var (
		output    string
		fromFrame int
		toFrame   int
		quality   int
	)
	fs.StringVar(&output, "o", "frames/%04d.png", "output path pattern with %d verb (.png or .jpg)")
	fs.StringVar(&output, "output", "frames/%04d.png", "output path pattern with %d verb (.png or .jpg)")
	fs.IntVar(&fromFrame, "from", 0, "first frame index (inclusive)")
	fs.IntVar(&toFrame, "to", 0, "last frame index (exclusive, 0 = end)")
	fs.IntVar(&quality, "quality", 90, "JPEG quality (1..100)")

	pos, err := parseInterleavedFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return fmt.Errorf("missing entry file\nUsage: mos frames <entry.tsx> [-o frames/%%04d.png]")
	}
	entry := pos[0]

	renderer, err := parseRenderer(cf.renderer)
	if err != nil {
		return err
	}

	isTTY := IsTTY(os.Stderr)
	colorize := isTTY && !cf.jsonMode
	ov, err := cf.toOverrides(colorize, os.Stderr)
	if err != nil {
		return err
	}

	prog, err := runtime.CompileProgram(entry, assets.NewCache())
	if err != nil {
		return errors.New(runtime.FormatError(err, nil, colorize))
	}
	loaded, err := runtime.LoadComposition(prog, ov)
	if err != nil {
		return err
	}

	if dir := filepath.Dir(output); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rctx, cancel := loaded.BindContext(ctx)
	defer cancel()

	progOut := io.Writer(os.Stderr)
	if cf.jsonMode {
		progOut = os.Stdout
	}
	pr := newProgressReporter(progOut, isTTY, cf.quiet, cf.jsonMode)

	start := time.Now()
	imagesOpts := render.Options{
		From:     fromFrame,
		To:       toFrame,
		Renderer: renderer,
		Workers:  cf.workers,
		Quality:  quality,
		Progress: pr.Update,
	}
	err = render.Images(rctx, loaded.Composition, output, imagesOpts)
	if err != nil && renderer == render.GPU && loaded.Err() == nil && gpuFailed(err) {
		warnGPUFallback(err)
		imagesOpts.Renderer = render.CPU
		err = render.Images(rctx, loaded.Composition, output, imagesOpts)
	}
	if jsErr := loaded.Err(); jsErr != nil {
		return jsErr
	}
	if err != nil {
		return err
	}

	total := loaded.Composition.Frames
	if toFrame > 0 {
		total = toFrame - fromFrame
	} else if fromFrame > 0 {
		total -= fromFrame
	}
	pr.Finish(output, time.Since(start), total)
	return nil
}

func runPreview(args []string) error {
	fs := flag.NewFlagSet("preview", flag.ContinueOnError)
	var cf commonFlags
	registerCommonFlags(fs, &cf)
	noWatch := false
	fs.BoolVar(&noWatch, "no-watch", false, "disable file watching / hot reload")

	pos, err := parseInterleavedFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return fmt.Errorf("missing entry file\nUsage: mos preview <entry.tsx>")
	}
	entry := pos[0]

	ov, err := cf.toOverrides(IsTTY(os.Stderr), os.Stderr)
	if err != nil {
		return err
	}

	return preview.Run(preview.Options{
		EntryPath: entry,
		Overrides: ov,
		Watch:     !noWatch,
	})
}

func runInspect(args []string) error {
	fs := flag.NewFlagSet("inspect", flag.ContinueOnError)
	var cf commonFlags
	registerCommonFlags(fs, &cf)

	pos, err := parseInterleavedFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return fmt.Errorf("missing entry file\nUsage: mos inspect <entry.tsx>")
	}
	entry := pos[0]

	ov, err := cf.toOverrides(IsTTY(os.Stderr) && !cf.jsonMode, os.Stderr)
	if err != nil {
		return err
	}

	prog, err := runtime.CompileProgram(entry, assets.NewCache())
	if err != nil {
		return errors.New(runtime.FormatError(err, nil, ov.Colorize))
	}
	loaded, err := runtime.LoadComposition(prog, ov)
	if err != nil {
		return err
	}

	if cf.jsonMode {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(loaded.Meta)
	}

	m := loaded.Meta
	fmt.Printf("Entry:       %s\n", m.EntryPath)
	fmt.Printf("Export:      %s\n", m.ExportName)
	fmt.Printf("Resolution:  %dx%d (scale %g -> %.0fx%.0f DIPs)\n",
		m.Width, m.Height, m.Scale, float64(m.Width)/float64(m.Scale), float64(m.Height)/float64(m.Scale))
	fmt.Printf("Framerate:   %g fps\n", m.FPS)
	fmt.Printf("Duration:    %d frames (%.2fs)\n", m.Frames, m.DurationSec)
	if m.Background != "" {
		fmt.Printf("Background:  %s\n", m.Background)
	}
	if m.Transparent {
		fmt.Printf("Transparent: true\n")
	}
	if m.MotionBlur.Samples > 1 {
		fmt.Printf("MotionBlur:  %d samples (shutter %g°)\n", m.MotionBlur.Samples, m.MotionBlur.Shutter)
	}
	if len(m.Exports) > 0 {
		fmt.Printf("Exports:     %s\n", strings.Join(m.Exports, ", "))
	}
	fmt.Printf("Modules:     %d file(s)\n", len(prog.Files))
	return nil
}

func runFonts(args []string) error {
	filter := ""
	if len(args) > 0 {
		filter = strings.ToLower(args[0])
	}
	fams := ui.FontFamilies()
	names := make([]string, 0, len(fams))
	for _, f := range fams {
		if filter != "" && !strings.Contains(strings.ToLower(f.Name), filter) {
			continue
		}
		names = append(names, f.Name)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Println(n)
	}
	return nil
}

func runUpgrade(args []string) error {
	fs := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	var (
		targetVer string
		checkOnly bool
		force     bool
	)
	fs.StringVar(&targetVer, "version", "", "install a specific version tag (e.g. v0.2.0)")
	fs.BoolVar(&checkOnly, "check", false, "check for updates without installing")
	fs.BoolVar(&force, "force", false, "reinstall even if already on the latest version")

	if _, err := parseInterleavedFlags(fs, args); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	res, err := updater.Upgrade(ctx, updater.UpgradeOptions{
		CurrentVersion: Version,
		TargetVersion:  targetVer,
		Force:          force,
		CheckOnly:      checkOnly,
		Out:            os.Stderr,
	})
	if err != nil {
		return err
	}

	if checkOnly {
		if updater.IsNewer(res.TargetVersion, res.CurrentVersion) {
			fmt.Printf("Update available: %s -> %s (run \"mos upgrade\")\n", res.CurrentVersion, res.TargetVersion)
		} else {
			fmt.Printf("mos %s is up to date (latest: %s)\n", res.CurrentVersion, res.TargetVersion)
		}
		return nil
	}

	if !res.Updated {
		fmt.Printf("mos %s is already up to date\n", res.CurrentVersion)
		return nil
	}

	if IsTTY(os.Stdout) {
		fmt.Printf("\033[32m✓\033[0m Upgraded mos \033[2m%s\033[0m → \033[1m%s\033[0m (%s)\n", res.CurrentVersion, res.TargetVersion, res.ExePath)
	} else {
		fmt.Printf("Upgraded mos %s -> %s (%s)\n", res.CurrentVersion, res.TargetVersion, res.ExePath)
	}
	return nil
}
