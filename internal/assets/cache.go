package assets

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	// Register all built-in pure-Go audio and image decoders so users need zero external deps.
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/flac"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/vorbis"
	_ "golang.org/x/image/webp"

	"github.com/egoist/mygo/plugins/render"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

type fileSig struct {
	modTime time.Time
	size    int64
}

type bitmapEntry struct {
	sig fileSig
	bmp *ui.Bitmap
}

type svgEntry struct {
	sig fileSig
	svg *ui.SVG
}

type soundEntry struct {
	sig   fileSig
	sound *render.Sound
}

type fontEntry struct {
	sig fileSig
}

// Cache holds decoded media assets shared across worker runtimes and hot reloads.
// File-backed entries automatically invalidate when mtime or file size changes.
type Cache struct {
	mu      sync.RWMutex
	nextID  atomic.Uint64
	deps    map[string]struct{}
	bitmaps map[string]bitmapEntry
	svgs    map[string]svgEntry
	sounds  map[string]soundEntry
	fonts   map[string]fontEntry
	shaders map[[32]byte]*shader.Shader

	// Handle tables indexed by opaque numeric ID handed to JS.
	bitmapByID map[uint64]*ui.Bitmap
	svgByID    map[uint64]*ui.SVG
	soundByID  map[uint64]*render.Sound

	// Dedup path -> ID for stable handle IDs.
	bitmapPathID map[string]uint64
	svgPathID    map[string]uint64
	soundPathID  map[string]uint64
}

// NewCache creates an empty thread-safe asset cache.
func NewCache() *Cache {
	return &Cache{
		deps:         make(map[string]struct{}),
		bitmaps:      make(map[string]bitmapEntry),
		svgs:         make(map[string]svgEntry),
		sounds:       make(map[string]soundEntry),
		fonts:        make(map[string]fontEntry),
		shaders:      make(map[[32]byte]*shader.Shader),
		bitmapByID:   make(map[uint64]*ui.Bitmap),
		svgByID:      make(map[uint64]*ui.SVG),
		soundByID:    make(map[uint64]*render.Sound),
		bitmapPathID: make(map[string]uint64),
		svgPathID:    make(map[string]uint64),
		soundPathID:  make(map[string]uint64),
	}
}

// ResolvePath resolves p against baseDir if p is relative, returning a cleaned absolute path.
func ResolvePath(baseDir, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(baseDir, p))
}

func statSig(path string) (fileSig, error) {
	info, err := os.Stat(path)
	if err != nil {
		return fileSig{}, err
	}
	return fileSig{modTime: info.ModTime(), size: info.Size()}, nil
}

// TrackFile records an external file dependency (for watch/hot-reload).
func (c *Cache) TrackFile(path string) {
	c.mu.Lock()
	c.deps[path] = struct{}{}
	c.mu.Unlock()
}

// Dependencies returns all asset file paths touched through this cache.
func (c *Cache) Dependencies() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]string, 0, len(c.deps))
	for p := range c.deps {
		out = append(out, p)
	}
	return out
}

// LoadBitmap loads and decodes a PNG, JPEG, GIF, or WebP image file.
func (c *Cache) LoadBitmap(path string) (uint64, *ui.Bitmap, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return 0, nil, err
	}
	sig, err := statSig(abs)
	if err != nil {
		return 0, nil, fmt.Errorf("loadImage %q: %w", path, err)
	}

	c.mu.RLock()
	if e, ok := c.bitmaps[abs]; ok && e.sig == sig {
		id := c.bitmapPathID[abs]
		c.mu.RUnlock()
		return id, e.bmp, nil
	}
	c.mu.RUnlock()

	data, err := os.ReadFile(abs)
	if err != nil {
		return 0, nil, fmt.Errorf("loadImage %q: %w", path, err)
	}
	bmp, err := ui.DecodeBitmap(data)
	if err != nil {
		return 0, nil, fmt.Errorf("loadImage %q: %w", path, err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.deps[abs] = struct{}{}
	id, ok := c.bitmapPathID[abs]
	if !ok {
		id = c.nextID.Add(1)
		c.bitmapPathID[abs] = id
	}
	c.bitmaps[abs] = bitmapEntry{sig: sig, bmp: bmp}
	c.bitmapByID[id] = bmp
	return id, bmp, nil
}

// Bitmap returns a cached bitmap by handle ID.
func (c *Cache) Bitmap(id uint64) (*ui.Bitmap, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	bmp, ok := c.bitmapByID[id]
	return bmp, ok
}

// LoadSVG loads and parses an SVG file.
func (c *Cache) LoadSVG(path string) (uint64, *ui.SVG, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return 0, nil, err
	}
	sig, err := statSig(abs)
	if err != nil {
		return 0, nil, fmt.Errorf("loadSVG %q: %w", path, err)
	}

	c.mu.RLock()
	if e, ok := c.svgs[abs]; ok && e.sig == sig {
		id := c.svgPathID[abs]
		c.mu.RUnlock()
		return id, e.svg, nil
	}
	c.mu.RUnlock()

	data, err := os.ReadFile(abs)
	if err != nil {
		return 0, nil, fmt.Errorf("loadSVG %q: %w", path, err)
	}
	svg, err := ui.ParseSVG(data)
	if err != nil {
		return 0, nil, fmt.Errorf("loadSVG %q: %w", path, err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.deps[abs] = struct{}{}
	id, ok := c.svgPathID[abs]
	if !ok {
		id = c.nextID.Add(1)
		c.svgPathID[abs] = id
	}
	c.svgs[abs] = svgEntry{sig: sig, svg: svg}
	c.svgByID[id] = svg
	return id, svg, nil
}

// ParseSVGString parses inline SVG markup and stores it in the handle table.
func (c *Cache) ParseSVGString(markup string) (uint64, *ui.SVG, error) {
	key := "inline-svg:" + fmt.Sprintf("%x", sha256.Sum256([]byte(markup)))
	c.mu.RLock()
	if e, ok := c.svgs[key]; ok {
		id := c.svgPathID[key]
		c.mu.RUnlock()
		return id, e.svg, nil
	}
	c.mu.RUnlock()

	svg, err := ui.ParseSVG([]byte(markup))
	if err != nil {
		return 0, nil, fmt.Errorf("parseSVG: %w", err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.svgs[key]; ok {
		return c.svgPathID[key], e.svg, nil
	}
	id := c.nextID.Add(1)
	c.svgPathID[key] = id
	c.svgs[key] = svgEntry{svg: svg}
	c.svgByID[id] = svg
	return id, svg, nil
}

// SVG returns a cached SVG by handle ID.
func (c *Cache) SVG(id uint64) (*ui.SVG, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	svg, ok := c.svgByID[id]
	return svg, ok
}

// LoadSound loads and decodes an audio file (WAV, MP3, OGG Vorbis, FLAC, AAC).
func (c *Cache) LoadSound(path string) (uint64, *render.Sound, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return 0, nil, err
	}
	sig, err := statSig(abs)
	if err != nil {
		return 0, nil, fmt.Errorf("loadSound %q: %w", path, err)
	}

	c.mu.RLock()
	if e, ok := c.sounds[abs]; ok && e.sig == sig {
		id := c.soundPathID[abs]
		c.mu.RUnlock()
		return id, e.sound, nil
	}
	c.mu.RUnlock()

	snd, err := render.OpenSound(abs)
	if err != nil {
		return 0, nil, fmt.Errorf("loadSound %q: %w", path, err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.deps[abs] = struct{}{}
	id, ok := c.soundPathID[abs]
	if !ok {
		id = c.nextID.Add(1)
		c.soundPathID[abs] = id
	}
	c.sounds[abs] = soundEntry{sig: sig, sound: snd}
	c.soundByID[id] = snd
	return id, snd, nil
}

// RegisterSound stores a procedurally generated *render.Sound and returns its handle ID.
func (c *Cache) RegisterSound(snd *render.Sound) uint64 {
	id := c.nextID.Add(1)
	c.mu.Lock()
	c.soundByID[id] = snd
	c.mu.Unlock()
	return id
}

// Sound returns a cached sound by handle ID.
func (c *Cache) Sound(id uint64) (*render.Sound, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	snd, ok := c.soundByID[id]
	return snd, ok
}

// LoadFont loads a TTF/OTF font file and registers it globally with mygo/ui.
func (c *Cache) LoadFont(path, family string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	sig, err := statSig(abs)
	if err != nil {
		return fmt.Errorf("loadFont %q: %w", path, err)
	}
	key := abs + "\x00" + family

	c.mu.RLock()
	if e, ok := c.fonts[key]; ok && e.sig == sig {
		c.mu.RUnlock()
		return nil
	}
	c.mu.RUnlock()

	data, err := os.ReadFile(abs)
	if err != nil {
		return fmt.Errorf("loadFont %q: %w", path, err)
	}
	if err := ui.RegisterFont(data, family); err != nil {
		return fmt.Errorf("loadFont %q: %w", path, err)
	}

	c.mu.Lock()
	c.deps[abs] = struct{}{}
	c.fonts[key] = fontEntry{sig: sig}
	c.mu.Unlock()
	return nil
}

// CompileShader compiles and caches a Kage fragment shader by source hash.
func (c *Cache) CompileShader(src string) (*shader.Shader, error) {
	sum := sha256.Sum256([]byte(src))
	c.mu.RLock()
	if sh, ok := c.shaders[sum]; ok {
		c.mu.RUnlock()
		return sh, nil
	}
	c.mu.RUnlock()

	sh, err := shader.Compile(src)
	if err != nil {
		return nil, fmt.Errorf("shader compile error: %w", err)
	}

	c.mu.Lock()
	c.shaders[sum] = sh
	c.mu.Unlock()
	return sh, nil
}
