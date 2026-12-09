package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/engine"
	"github.com/egoist/motionscript/internal/assets"
	"github.com/egoist/motionscript/internal/jsx"
)

// Virtual module JS shims compiled once per process.
var (
	virtualOnce     sync.Once
	motionscriptMod *moejs.Module
	jsxRuntimeMod   *moejs.Module
	virtualInitErr  error
)

const motionscriptShimSrc = `
const b = import.meta.binding;
if (b === undefined) throw new Error('Cannot import "motionscript": runtime not initialized');
export default b;
export const defineVideo = b.defineVideo;
export const jsx = b.jsx;
export const jsxs = b.jsx;
export const jsxDEV = b.jsx;
export const Fragment = b.Fragment;
export const Box = b.Box;
export const Column = b.Column;
export const Row = b.Row;
export const Stack = b.Stack;
export const ZStack = b.Stack;
export const Layer = b.Layer;
export const Grid = b.Grid;
export const Spacer = b.Spacer;
export const Divider = b.Divider;
export const Text = b.Text;
export const RichText = b.RichText;
export const Image = b.Image;
export const SVG = b.SVG;
export const Icon = b.Icon;
export const Path = b.Path;
export const Canvas = b.Canvas;
export const Code = b.Code;
export const Markdown = b.Markdown;
export const Shader = b.Shader;
export const Sequence = b.Sequence;
export const Audio = b.Audio;
export const Button = b.Button;
export const PrimaryButton = b.PrimaryButton;
export const Badge = b.Badge;
export const Switch = b.Switch;
export const Slider = b.Slider;
export const ProgressBar = b.ProgressBar;
export const Spinner = b.Spinner;
export const interpolate = b.interpolate;
export const interpolateColor = b.interpolateColor;
export const spring = b.spring;
export const springIn = b.springIn;
export const ease = b.ease;
export const clamp = b.clamp;
export const lerp = b.lerp;
export const remap = b.remap;
export const linearGradient = b.linearGradient;
export const radialGradient = b.radialGradient;
export const conicGradient = b.conicGradient;
export const stripes = b.stripes;
export const loadImage = b.loadImage;
export const loadSVG = b.loadSVG;
export const parseSVG = b.parseSVG;
export const loadSound = b.loadSound;
export const loadFont = b.loadFont;
export const createSound = b.createSound;
export const synthSound = b.synthSound;
export const readText = b.readText;
export const readJSON = b.readJSON;
`

const jsxRuntimeShimSrc = `
const b = import.meta.binding;
if (b === undefined) throw new Error('Cannot import "motionscript/jsx-runtime": runtime not initialized');
export const jsx = b.jsx;
export const jsxs = b.jsx;
export const jsxDEV = b.jsx;
export const Fragment = b.Fragment;
`

func ensureVirtualModules() error {
	virtualOnce.Do(func() {
		motionscriptMod, virtualInitErr = moejs.Compile("motionscript", motionscriptShimSrc)
		if virtualInitErr != nil {
			return
		}
		jsxRuntimeMod, virtualInitErr = moejs.Compile("motionscript/jsx-runtime", jsxRuntimeShimSrc)
	})
	return virtualInitErr
}

// Program is a compiled and linked ES module graph rooted at an entry file.
// It is immutable and safe to load into any number of concurrent worker runtimes.
type Program struct {
	EntryPath string
	BaseDir   string
	Module    *moejs.Module
	Files     []string
	Assets    *assets.Cache
	importer  *moejs.Importer
	mu        sync.Mutex
	compiled  map[string]*moejs.Module
}

// CompileProgram compiles and links the entry file (.tsx/.jsx/.ts/.js/.mjs)
// and all statically imported modules.
func CompileProgram(entryPath string, cache *assets.Cache) (*Program, error) {
	if err := ensureVirtualModules(); err != nil {
		return nil, fmt.Errorf("init virtual modules: %w", err)
	}
	absEntry, err := filepath.Abs(entryPath)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(absEntry); err != nil {
		return nil, fmt.Errorf("open %q: %w", entryPath, err)
	}
	if cache == nil {
		cache = assets.NewCache()
	}

	p := &Program{
		EntryPath: absEntry,
		BaseDir:   filepath.Dir(absEntry),
		Assets:    cache,
		compiled:  make(map[string]*moejs.Module),
	}

	entryMod, err := p.compileFile(absEntry)
	if err != nil {
		return nil, err
	}
	linked, err := moejs.Link(entryMod, p.resolve)
	if err != nil {
		return nil, err
	}
	p.Module = linked

	p.Files = make([]string, 0, len(p.compiled))
	for f := range p.compiled {
		p.Files = append(p.Files, f)
	}
	slices.Sort(p.Files)

	p.importer = &moejs.Importer{
		Resolve: p.resolve,
		Meta:    p.populateMeta,
	}
	return p, nil
}

// AllWatchedFiles returns every JS/TS/JSON module file plus every asset file loaded through the cache.
func (p *Program) AllWatchedFiles() []string {
	seen := make(map[string]struct{}, len(p.Files)+8)
	out := make([]string, 0, len(p.Files)+8)
	for _, f := range p.Files {
		seen[f] = struct{}{}
		out = append(out, f)
	}
	if p.Assets != nil {
		for _, f := range p.Assets.Dependencies() {
			if _, ok := seen[f]; !ok {
				seen[f] = struct{}{}
				out = append(out, f)
			}
		}
	}
	slices.Sort(out)
	return out
}

func (p *Program) resolve(referrer moejs.Referrer, specifier string) (*moejs.Module, error) {
	switch specifier {
	case "motionscript":
		return motionscriptMod, nil
	case "motionscript/jsx-runtime", "motionscript/jsx-dev-runtime":
		return jsxRuntimeMod, nil
	}

	if !strings.HasPrefix(specifier, ".") && !strings.HasPrefix(specifier, "/") {
		return nil, fmt.Errorf("unknown module %q (only built-in \"motionscript\" and relative file imports are supported)", specifier)
	}

	baseDir := p.BaseDir
	if referrer != nil && referrer.Name() != "" && filepath.IsAbs(referrer.Name()) {
		baseDir = filepath.Dir(referrer.Name())
	}

	target, err := resolveFilePath(baseDir, specifier)
	if err != nil {
		return nil, err
	}
	return p.compileFile(target)
}

var resolveExts = []string{"", ".tsx", ".ts", ".jsx", ".js", ".mjs", ".json"}

func resolveFilePath(baseDir, specifier string) (string, error) {
	raw := specifier
	if !filepath.IsAbs(raw) {
		raw = filepath.Join(baseDir, specifier)
	}
	raw = filepath.Clean(raw)

	// Try direct path + extensions
	for _, ext := range resolveExts {
		cand := raw + ext
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand, nil
		}
	}
	// Try directory index files
	for _, ext := range []string{".tsx", ".ts", ".jsx", ".js", ".mjs"} {
		cand := filepath.Join(raw, "index"+ext)
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand, nil
		}
	}
	return "", fmt.Errorf("module not found: %q (from %s)", specifier, baseDir)
}

func (p *Program) compileFile(absPath string) (*moejs.Module, error) {
	p.mu.Lock()
	if mod, ok := p.compiled[absPath]; ok {
		p.mu.Unlock()
		return mod, nil
	}
	p.mu.Unlock()

	raw, err := os.ReadFile(absPath)
	if err != nil {
		return nil, err
	}
	src := string(raw)
	// Strip UTF-8 BOM if present
	src = strings.TrimPrefix(src, "\uFEFF")
	// Preserve line count if file starts with a shebang
	if strings.HasPrefix(src, "#!") {
		if nl := strings.IndexByte(src, '\n'); nl >= 0 {
			src = "//" + src[2:nl] + src[nl:]
		} else {
			src = "//" + src[2:]
		}
	}

	ext := strings.ToLower(filepath.Ext(absPath))
	var mod *moejs.Module

	switch ext {
	case ".json":
		mod, err = moejs.Compile(absPath, "export default "+src+";")
	case ".tsx", ".jsx":
		var transformed string
		transformed, err = jsx.Transform(absPath, src)
		if err != nil {
			return nil, err
		}
		if ext == ".tsx" {
			mod, err = moejs.CompileTS(absPath, transformed)
		} else {
			mod, err = moejs.Compile(absPath, transformed)
		}
	case ".ts", ".mts":
		mod, err = moejs.CompileTS(absPath, src)
	default:
		mod, err = moejs.Compile(absPath, src)
	}
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	p.compiled[absPath] = mod
	p.mu.Unlock()
	return mod, nil
}

func (p *Program) populateMeta(r *moejs.Realm, m *moejs.Module, meta *moejs.Object) error {
	if m == motionscriptMod || m == jsxRuntimeMod {
		b := buildMotionScriptBinding(r, p.BaseDir, p.Assets)
		meta.DefineOwnDataFast(r, kBinding, engine.ObjectValue(b), 7)
		return nil
	}
	if name := m.Name(); name != "" {
		meta.DefineOwnDataFast(r, kURL, engine.StringValue(r.InternGoString("file://"+name)), 7)
		meta.DefineOwnDataFast(r, kFilename, engine.StringValue(r.InternGoString(name)), 7)
		meta.DefineOwnDataFast(r, kDirname, engine.StringValue(r.InternGoString(filepath.Dir(name))), 7)
	}
	return nil
}
