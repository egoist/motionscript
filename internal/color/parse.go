package color

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
)

var (
	cacheMu sync.RWMutex
	cache   = make(map[string]style.Color, 128)
)

const maxCacheEntries = 2048

// Parse parses a CSS color string into a style.Color.
// Supported formats:
//   - Hex: #rgb, #rgba, #rrggbb, #rrggbbaa
//   - Functional: rgb(), rgba(), hsl(), hsla(), oklch(), color(display-p3 ...)
//   - Named CSS colors (e.g. "transparent", "white", "black", "cornflowerblue")
func Parse(raw string) (style.Color, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return style.Color{}, fmt.Errorf("empty color")
	}

	cacheMu.RLock()
	if c, ok := cache[s]; ok {
		cacheMu.RUnlock()
		return c, nil
	}
	cacheMu.RUnlock()

	c, err := parseUncached(s)
	if err != nil {
		return style.Color{}, err
	}

	cacheMu.Lock()
	if len(cache) >= maxCacheEntries {
		clear(cache)
	}
	cache[s] = c
	cacheMu.Unlock()
	return c, nil
}

func parseUncached(s string) (style.Color, error) {
	if s[0] == '#' {
		c, err := style.ParseHex(s)
		if err != nil {
			return style.Color{}, fmt.Errorf("invalid hex color %q: %w", s, err)
		}
		return c, nil
	}

	lower := strings.ToLower(s)
	if c, ok := namedColors[lower]; ok {
		return c, nil
	}

	openIdx := strings.IndexByte(lower, '(')
	if openIdx <= 0 || lower[len(lower)-1] != ')' {
		return style.Color{}, fmt.Errorf("invalid color %q", s)
	}
	fn := strings.TrimSpace(lower[:openIdx])
	args := strings.TrimSpace(lower[openIdx+1 : len(lower)-1])

	switch fn {
	case "rgb", "rgba":
		return parseRGB(args, s)
	case "hsl", "hsla":
		return parseHSL(args, s)
	case "oklch":
		return parseOKLCH(args, s)
	case "color":
		return parseColorFn(args, s)
	default:
		return style.Color{}, fmt.Errorf("unsupported color function %q in %q", fn, s)
	}
}

func splitColorArgs(args string) (parts []string, alpha string, hasAlpha bool) {
	if slash := strings.IndexByte(args, '/'); slash >= 0 {
		alpha = strings.TrimSpace(args[slash+1:])
		args = strings.TrimSpace(args[:slash])
		hasAlpha = true
	}
	if strings.ContainsRune(args, ',') {
		raw := strings.Split(args, ",")
		for _, p := range raw {
			if p = strings.TrimSpace(p); p != "" {
				parts = append(parts, p)
			}
		}
	} else {
		parts = strings.Fields(args)
	}
	return parts, alpha, hasAlpha
}

func parseAlpha(tok string) (float32, error) {
	if strings.HasSuffix(tok, "%") {
		v, err := strconv.ParseFloat(strings.TrimSuffix(tok, "%"), 64)
		if err != nil {
			return 0, err
		}
		return clamp01(v / 100), nil
	}
	v, err := strconv.ParseFloat(tok, 64)
	if err != nil {
		return 0, err
	}
	return clamp01(v), nil
}

func parseChannel255(tok string) (uint8, error) {
	if strings.HasSuffix(tok, "%") {
		v, err := strconv.ParseFloat(strings.TrimSuffix(tok, "%"), 64)
		if err != nil {
			return 0, err
		}
		return clampU8(math.Round(v * 2.55)), nil
	}
	v, err := strconv.ParseFloat(tok, 64)
	if err != nil {
		return 0, err
	}
	return clampU8(math.Round(v)), nil
}

func parseRGB(args, orig string) (style.Color, error) {
	parts, alphaStr, hasAlpha := splitColorArgs(args)
	if !hasAlpha && len(parts) == 4 {
		alphaStr = parts[3]
		parts = parts[:3]
		hasAlpha = true
	}
	if len(parts) != 3 {
		return style.Color{}, fmt.Errorf("invalid rgb color %q", orig)
	}
	r, err := parseChannel255(parts[0])
	if err != nil {
		return style.Color{}, fmt.Errorf("invalid rgb color %q: %w", orig, err)
	}
	g, err := parseChannel255(parts[1])
	if err != nil {
		return style.Color{}, fmt.Errorf("invalid rgb color %q: %w", orig, err)
	}
	b, err := parseChannel255(parts[2])
	if err != nil {
		return style.Color{}, fmt.Errorf("invalid rgb color %q: %w", orig, err)
	}
	if !hasAlpha {
		return style.RGB(r, g, b), nil
	}
	a, err := parseAlpha(alphaStr)
	if err != nil {
		return style.Color{}, fmt.Errorf("invalid rgb alpha in %q: %w", orig, err)
	}
	return style.RGBA(r, g, b, a), nil
}

func parseAngle(tok string) (float64, error) {
	switch {
	case strings.HasSuffix(tok, "deg"):
		return strconv.ParseFloat(strings.TrimSuffix(tok, "deg"), 64)
	case strings.HasSuffix(tok, "rad"):
		v, err := strconv.ParseFloat(strings.TrimSuffix(tok, "rad"), 64)
		return v * 180 / math.Pi, err
	case strings.HasSuffix(tok, "grad"):
		v, err := strconv.ParseFloat(strings.TrimSuffix(tok, "grad"), 64)
		return v * 0.9, err
	case strings.HasSuffix(tok, "turn"):
		v, err := strconv.ParseFloat(strings.TrimSuffix(tok, "turn"), 64)
		return v * 360, err
	default:
		return strconv.ParseFloat(tok, 64)
	}
}

func parsePercentOrUnit(tok string) (float64, error) {
	if strings.HasSuffix(tok, "%") {
		v, err := strconv.ParseFloat(strings.TrimSuffix(tok, "%"), 64)
		return v / 100, err
	}
	return strconv.ParseFloat(tok, 64)
}

func parseHSL(args, orig string) (style.Color, error) {
	parts, alphaStr, hasAlpha := splitColorArgs(args)
	if !hasAlpha && len(parts) == 4 {
		alphaStr = parts[3]
		parts = parts[:3]
		hasAlpha = true
	}
	if len(parts) != 3 {
		return style.Color{}, fmt.Errorf("invalid hsl color %q", orig)
	}
	h, err := parseAngle(parts[0])
	if err != nil {
		return style.Color{}, fmt.Errorf("invalid hsl hue in %q", orig)
	}
	sat, err := parsePercentOrUnit(parts[1])
	if err != nil {
		return style.Color{}, fmt.Errorf("invalid hsl saturation in %q", orig)
	}
	lig, err := parsePercentOrUnit(parts[2])
	if err != nil {
		return style.Color{}, fmt.Errorf("invalid hsl lightness in %q", orig)
	}
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	sat = max(0, min(1, sat))
	lig = max(0, min(1, lig))

	c := (1 - math.Abs(2*lig-1)) * sat
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := lig - c/2
	var rf, gf, bf float64
	switch {
	case h < 60:
		rf, gf, bf = c, x, 0
	case h < 120:
		rf, gf, bf = x, c, 0
	case h < 180:
		rf, gf, bf = 0, c, x
	case h < 240:
		rf, gf, bf = 0, x, c
	case h < 300:
		rf, gf, bf = x, 0, c
	default:
		rf, gf, bf = c, 0, x
	}
	r := clampU8(math.Round((rf + m) * 255))
	g := clampU8(math.Round((gf + m) * 255))
	b := clampU8(math.Round((bf + m) * 255))
	if !hasAlpha {
		return style.RGB(r, g, b), nil
	}
	a, err := parseAlpha(alphaStr)
	if err != nil {
		return style.Color{}, fmt.Errorf("invalid hsl alpha in %q", orig)
	}
	return style.RGBA(r, g, b, a), nil
}

func parseOKLCH(args, orig string) (style.Color, error) {
	parts, alphaStr, hasAlpha := splitColorArgs(args)
	if !hasAlpha && len(parts) == 4 {
		alphaStr = parts[3]
		parts = parts[:3]
		hasAlpha = true
	}
	if len(parts) != 3 {
		return style.Color{}, fmt.Errorf("invalid oklch color %q", orig)
	}
	l, err := parsePercentOrUnit(parts[0])
	if err != nil {
		return style.Color{}, fmt.Errorf("invalid oklch lightness in %q", orig)
	}
	ch, err := strconv.ParseFloat(parts[1], 64)
	if err != nil {
		return style.Color{}, fmt.Errorf("invalid oklch chroma in %q", orig)
	}
	h, err := parseAngle(parts[2])
	if err != nil {
		return style.Color{}, fmt.Errorf("invalid oklch hue in %q", orig)
	}
	c := style.Oklch(float32(l), float32(ch), float32(h))
	if hasAlpha {
		a, err := parseAlpha(alphaStr)
		if err != nil {
			return style.Color{}, fmt.Errorf("invalid oklch alpha in %q", orig)
		}
		c = c.Alpha(a)
	}
	return c, nil
}

func parseColorFn(args, orig string) (style.Color, error) {
	parts, alphaStr, hasAlpha := splitColorArgs(args)
	if len(parts) != 4 {
		return style.Color{}, fmt.Errorf("invalid color() %q", orig)
	}
	space := parts[0]
	r, err1 := parsePercentOrUnit(parts[1])
	g, err2 := parsePercentOrUnit(parts[2])
	b, err3 := parsePercentOrUnit(parts[3])
	if err1 != nil || err2 != nil || err3 != nil {
		return style.Color{}, fmt.Errorf("invalid color() channels in %q", orig)
	}
	var c style.Color
	switch space {
	case "display-p3":
		c = style.P3(float32(r), float32(g), float32(b))
	case "srgb":
		c = style.RGB(clampU8(math.Round(r*255)), clampU8(math.Round(g*255)), clampU8(math.Round(b*255)))
	default:
		return style.Color{}, fmt.Errorf("unsupported color space %q in %q", space, orig)
	}
	if hasAlpha {
		a, err := parseAlpha(alphaStr)
		if err != nil {
			return style.Color{}, fmt.Errorf("invalid alpha in %q", orig)
		}
		c = c.Alpha(a)
	}
	return c, nil
}

func clamp01(v float64) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return float32(v)
}

func clampU8(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// FormatHex formats a style.Color as #rrggbb or #rrggbbaa.
func FormatHex(c style.Color) string {
	s := c.SRGB()
	if s.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", s.R, s.G, s.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", s.R, s.G, s.B, s.A)
}

var namedColors = map[string]style.Color{
	"transparent":          style.Transparent,
	"black":                style.RGB(0, 0, 0),
	"white":                style.RGB(255, 255, 255),
	"red":                  style.RGB(255, 0, 0),
	"green":                style.RGB(0, 128, 0),
	"lime":                 style.RGB(0, 255, 0),
	"blue":                 style.RGB(0, 0, 255),
	"yellow":               style.RGB(255, 255, 0),
	"cyan":                 style.RGB(0, 255, 255),
	"aqua":                 style.RGB(0, 255, 255),
	"magenta":              style.RGB(255, 0, 255),
	"fuchsia":              style.RGB(255, 0, 255),
	"silver":               style.RGB(192, 192, 192),
	"gray":                 style.RGB(128, 128, 128),
	"grey":                 style.RGB(128, 128, 128),
	"maroon":               style.RGB(128, 0, 0),
	"olive":                style.RGB(128, 128, 0),
	"purple":               style.RGB(128, 0, 128),
	"teal":                 style.RGB(0, 128, 128),
	"navy":                 style.RGB(0, 0, 128),
	"orange":               style.RGB(255, 165, 0),
	"orangered":            style.RGB(255, 69, 0),
	"pink":                 style.RGB(255, 192, 203),
	"hotpink":              style.RGB(255, 105, 180),
	"deeppink":             style.RGB(255, 20, 147),
	"gold":                 style.RGB(255, 215, 0),
	"indigo":               style.RGB(75, 0, 130),
	"violet":               style.RGB(238, 130, 238),
	"coral":                style.RGB(255, 127, 80),
	"tomato":               style.RGB(255, 99, 71),
	"crimson":              style.RGB(220, 20, 60),
	"salmon":               style.RGB(250, 128, 114),
	"skyblue":              style.RGB(135, 206, 235),
	"deepskyblue":          style.RGB(0, 191, 255),
	"dodgerblue":           style.RGB(30, 144, 255),
	"cornflowerblue":       style.RGB(100, 149, 237),
	"royalblue":            style.RGB(65, 105, 225),
	"steelblue":            style.RGB(70, 130, 180),
	"slateblue":            style.RGB(106, 90, 205),
	"mediumpurple":         style.RGB(147, 112, 219),
	"rebeccapurple":        style.RGB(102, 51, 153),
	"turquoise":            style.RGB(64, 224, 208),
	"springgreen":          style.RGB(0, 255, 127),
	"mediumseagreen":       style.RGB(60, 179, 113),
	"forestgreen":          style.RGB(34, 139, 34),
	"seagreen":             style.RGB(46, 139, 87),
	"darkgreen":            style.RGB(0, 100, 0),
	"darkred":              style.RGB(139, 0, 0),
	"darkblue":             style.RGB(0, 0, 139),
	"darkgray":             style.RGB(169, 169, 169),
	"darkgrey":             style.RGB(169, 169, 169),
	"lightgray":            style.RGB(211, 211, 211),
	"lightgrey":            style.RGB(211, 211, 211),
	"dimgray":              style.RGB(105, 105, 105),
	"dimgrey":              style.RGB(105, 105, 105),
	"slategray":            style.RGB(112, 128, 144),
	"slategrey":            style.RGB(112, 128, 144),
	"darkslategray":        style.RGB(47, 79, 79),
	"darkslategrey":        style.RGB(47, 79, 79),
	"whitesmoke":           style.RGB(245, 245, 245),
	"snow":                 style.RGB(255, 250, 250),
	"ivory":                style.RGB(255, 255, 240),
	"beige":                style.RGB(245, 245, 220),
	"wheat":                style.RGB(245, 222, 179),
	"tan":                  style.RGB(210, 180, 140),
	"chocolate":            style.RGB(210, 105, 30),
	"brown":                style.RGB(165, 42, 42),
	"sienna":               style.RGB(160, 82, 45),
	"khaki":                style.RGB(240, 230, 140),
	"lavender":             style.RGB(230, 230, 250),
	"plum":                 style.RGB(221, 160, 221),
	"orchid":               style.RGB(218, 112, 214),
	"mintcream":            style.RGB(245, 255, 250),
	"aliceblue":            style.RGB(240, 248, 255),
	"midnightblue":         style.RGB(25, 25, 112),
}
