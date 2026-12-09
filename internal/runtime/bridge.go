package runtime

import (
	"crypto/sha256"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MoeForge/moejs/engine"
	"github.com/egoist/motionscript/internal/assets"
	"github.com/egoist/motionscript/internal/color"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/shader"
	"github.com/egoist/mygo/ui/syntax"
)

type shapeEntry struct {
	key  engine.PropertyKey
	slot uint32
}

type borderParsed struct {
	w  float32
	bs s.LineStyle
	c  s.Color
	ok bool
}

type codeLineTokens struct {
	text   string
	tokens []syntax.Token
}

var (
	shorthandMu  sync.RWMutex
	borderCache  = make(map[string]borderParsed, 64)
	shadowCache  = make(map[string]s.BoxShadow, 64)
	linGradCache = make(map[string]ui.LinearGradient, 64)
	codeTokCache = make(map[[32]byte][]codeLineTokens, 32)
)

// frameBridge walks a JS VNode tree returned by render(frame) and builds
// native mygo/ui elements directly with zero ToGo/JSON allocations.
type frameBridge struct {
	r          *engine.Realm
	st         *realmState
	baseDir    string
	cache      *assets.Cache
	pixelW     int
	pixelH     int
	scale      float32
	onError    func(error)
	hadErr     bool
	shapeCache map[*engine.Shape][]shapeEntry
	attrsBuf   []s.Attr
}

func (b *frameBridge) fail(err error) {
	if err == nil || b.hadErr {
		return
	}
	b.hadErr = true
	if b.onError != nil {
		b.onError(err)
	}
}

func (b *frameBridge) mountValue(v engine.Value, f render.Frame) {
	if b.hadErr || v.IsNullish() || v.IsBool() {
		return
	}

	// Text primitives rendered directly
	if v.IsString() {
		ui.Text(v.AsString().GoString())
		return
	}
	if v.IsNumber() {
		ui.Text(strconv.FormatFloat(v.AsNumber(), 'f', -1, 64))
		return
	}

	// Arrays (e.g. items.map(...))
	if engine.IsArray(v) {
		arr := v.AsObject()
		if arr.IsDenseArray() {
			for _, elem := range arr.Elements() {
				if elem.IsHole() {
					continue
				}
				b.mountValue(elem, f)
				if b.hadErr {
					return
				}
			}
		} else {
			n := arr.ArrayLength()
			for i := uint32(0); i < n; i++ {
				elem, err := arr.GetIndex(b.r, i)
				if err != nil {
					b.fail(err)
					return
				}
				b.mountValue(elem, f)
				if b.hadErr {
					return
				}
			}
		}
		return
	}

	if !v.IsObject() {
		return
	}

	obj := v.AsObject()
	kindVal, ok := obj.GetOwnDataValue(kKind)
	if !ok || !kindVal.IsNumber() {
		return
	}
	kind := nodeKind(int32(kindVal.AsNumber()))

	var props *engine.Object
	if pv, ok := obj.GetOwnDataValue(kProps); ok && pv.IsObject() {
		props = pv.AsObject()
	}
	children := engine.Undefined()
	if cv, ok := obj.GetOwnDataValue(kChildren); ok {
		children = cv
	}

	b.mountNode(kind, props, children, f)
}

func (b *frameBridge) mountNode(kind nodeKind, props *engine.Object, children engine.Value, f render.Frame) {
	switch kind {
	case nodeFragment:
		b.mountValue(children, f)

	case nodeSequence:
		b.mountSequence(props, children, f)

	case nodeAudio:
		b.mountAudio(props, f)

	case nodeBox:
		el := ui.Box()
		b.applyElementProps(el, props)
		if !children.IsNullish() {
			el.Children(func() { b.mountValue(children, f) })
		}

	case nodeColumn:
		el := ui.Column()
		b.applyElementProps(el, props)
		if !children.IsNullish() {
			el.Children(func() { b.mountValue(children, f) })
		}

	case nodeRow:
		el := ui.Row()
		b.applyElementProps(el, props)
		if !children.IsNullish() {
			el.Children(func() { b.mountValue(children, f) })
		}

	case nodeStack:
		el := ui.ZStack()
		b.applyElementProps(el, props)
		if !children.IsNullish() {
			el.Children(func() { b.mountValue(children, f) })
		}

	case nodeLayer:
		el := render.Layer()
		b.applyElementProps(el, props)
		if !children.IsNullish() {
			el.Children(func() { b.mountValue(children, f) })
		}

	case nodeGrid:
		el := ui.Box()
		b.applyElementProps(el, props)
		if !children.IsNullish() {
			el.Children(func() { b.mountValue(children, f) })
		}

	case nodeSpacer:
		el := ui.Spacer()
		b.applyElementProps(el, props)

	case nodeDivider:
		el := ui.Divider()
		b.applyElementProps(el, props)

	case nodeText:
		txt := b.collectText(children)
		el := ui.Text(txt)
		b.applyElementProps(el, props)

	case nodeRichText:
		el := ui.RichText(func() {
			b.mountValue(children, f)
		})
		b.applyElementProps(el, props)

	case nodeImage:
		b.mountImage(props)

	case nodeSVG:
		b.mountSVG(props)

	case nodeIcon:
		b.mountIcon(props)

	case nodePath:
		b.mountPath(props)

	case nodeCanvas:
		b.mountCanvas(props)

	case nodeCode:
		b.mountCode(props, children)

	case nodeMarkdown:
		b.mountMarkdown(props, children)

	case nodeShader:
		b.mountShader(props)

	case nodeButton:
		label := b.propOrChildString(props, kLabel, children)
		el := ui.Button(label)
		b.applyElementProps(el, props)

	case nodePrimaryButton:
		label := b.propOrChildString(props, kLabel, children)
		el := ui.PrimaryButton(label)
		b.applyElementProps(el, props)

	case nodeBadge:
		label := b.propOrChildString(props, kLabel, children)
		el := ui.Badge(label)
		b.applyElementProps(el, props)

	case nodeSwitch:
		checked := false
		label := ""
		if props != nil {
			if v, ok := props.GetOwnDataValue(kChecked); ok {
				checked = engine.ToBoolean(v)
			}
			if v, ok := props.GetOwnDataValue(kLabel); ok && v.IsString() {
				label = v.AsString().GoString()
			}
		}
		el := ui.Switch(ui.NewSignal(checked), label)
		b.applyElementProps(el, props)

	case nodeSlider:
		val := 0.0
		lo, hi := 0.0, 1.0
		if props != nil {
			val = getOptFloat(props, kValue, 0)
			lo = getOptFloat(props, kMin, 0)
			hi = getOptFloat(props, kMax, 1)
		}
		el := ui.Slider(ui.NewSignal(val), lo, hi)
		b.applyElementProps(el, props)

	case nodeProgressBar:
		val := 0.0
		if props != nil {
			val = getOptFloat(props, kValue, 0)
		}
		el := ui.ProgressBar(val)
		b.applyElementProps(el, props)

	case nodeSpinner:
		el := ui.Spinner()
		b.applyElementProps(el, props)
	}
}

func (b *frameBridge) mountSequence(props *engine.Object, children engine.Value, f render.Frame) {
	from := 0
	count := 0
	if props != nil {
		if v, ok := props.GetOwnDataValue(kFrom); ok && v.IsNumber() {
			from = int(math.Round(v.AsNumber()))
		}
		if v, ok := props.GetOwnDataValue(kDuration); ok && v.IsNumber() {
			count = int(math.Round(v.AsNumber()))
		} else if v, ok := props.GetOwnDataValue(kFrames); ok && v.IsNumber() {
			count = int(math.Round(v.AsNumber()))
		}
	}

	g := f.Shift(from, count)
	if !g.Shows() {
		return
	}

	// Render inside an absolute Layer so sequences naturally overlay unless styled otherwise.
	layer := render.Layer()
	b.applyElementProps(layer, props)
	layer.Children(func() {
		if engine.IsCallable(children) {
			seqFrameObj := buildFrameObject(b.st, b.r, g, b.pixelW, b.pixelH, b.scale)
			arg := [1]engine.Value{seqFrameObj}
			res, err := b.r.CallObject(children.AsObject(), engine.Undefined(), arg[:])
			if err != nil {
				b.fail(err)
				return
			}
			b.mountValue(res, g)
			return
		}
		b.mountValue(children, g)
	})
}

func (b *frameBridge) mountAudio(props *engine.Object, f render.Frame) {
	if props == nil {
		return
	}
	srcVal, ok := props.GetOwnDataValue(kSrc)
	if !ok || srcVal.IsNullish() {
		return
	}
	snd, err := resolveSound(b.baseDir, b.cache, srcVal)
	if err != nil {
		b.fail(err)
		return
	}

	// Optional local from/duration offset on <Audio> itself
	targetFrame := f
	from := 0
	dur := 0
	hasRange := false
	if v, ok := props.GetOwnDataValue(kFrom); ok && v.IsNumber() {
		from = int(math.Round(v.AsNumber()))
		hasRange = true
	}
	if v, ok := props.GetOwnDataValue(kDuration); ok && v.IsNumber() {
		dur = int(math.Round(v.AsNumber()))
		hasRange = true
	}
	if hasRange {
		targetFrame = f.Shift(from, dur)
		if !targetFrame.Shows() {
			return
		}
	}

	vol := 1.0
	if v, ok := props.GetOwnDataValue(kVolume); ok && v.IsNumber() {
		vol = max(0, v.AsNumber())
	}
	var startDur time.Duration
	if v, ok := props.GetOwnDataValue(kStart); ok && v.IsNumber() {
		startDur = time.Duration(v.AsNumber() * float64(time.Second))
	}
	loop := false
	if v, ok := props.GetOwnDataValue(kLoop); ok {
		loop = engine.ToBoolean(v)
	}

	// Always pass VolumeFunc so volume == 0 stays genuinely silent
	// (render.AudioOptions treats Volume == 0 as default 1.0 when VolumeFunc is nil).
	targetFrame.Audio(snd, render.AudioOptions{
		VolumeFunc: func() float64 { return vol },
		Start:      startDur,
		Loop:       loop,
	})
}

func (b *frameBridge) mountImage(props *engine.Object) {
	if props == nil {
		return
	}
	srcVal, ok := props.GetOwnDataValue(kSrc)
	if !ok || srcVal.IsNullish() {
		return
	}
	src, err := resolveImageSource(b.baseDir, b.cache, srcVal)
	if err != nil {
		b.fail(err)
		return
	}
	var img *ui.ImageElement
	switch v := src.(type) {
	case *ui.Bitmap:
		img = ui.Image(v)
	case *ui.SVG:
		img = ui.Image(v)
	default:
		return
	}
	if fv, ok := props.GetOwnDataValue(kFit); ok && !fv.IsNullish() {
		img.Fit(parseImageFit(fv))
	}
	if pv, ok := props.GetOwnDataValue(kObjectPosition); ok && !pv.IsNullish() {
		pt := parsePoint(b.r, pv)
		img.ObjectPosition(pt.X, pt.Y)
	}
	if gv, ok := props.GetOwnDataValue(kGrayscale); ok && !gv.IsNullish() {
		if gv.IsNumber() {
			img.Grayscale(gv.AsNumber() > 0)
		} else {
			img.Grayscale(engine.ToBoolean(gv))
		}
	}
	b.applyElementProps(img.Element, props)
}

func (b *frameBridge) mountSVG(props *engine.Object) {
	if props == nil {
		return
	}
	srcVal, ok := props.GetOwnDataValue(kSrc)
	if !ok || srcVal.IsNullish() {
		return
	}
	svg, err := resolveSVG(b.baseDir, b.cache, srcVal)
	if err != nil {
		b.fail(err)
		return
	}
	img := ui.Image(svg)
	if fv, ok := props.GetOwnDataValue(kFit); ok && !fv.IsNullish() {
		img.Fit(parseImageFit(fv))
	}
	b.applyElementProps(img.Element, props)
}

func (b *frameBridge) mountIcon(props *engine.Object) {
	if props == nil {
		return
	}
	srcVal, ok := props.GetOwnDataValue(kSrc)
	if !ok || srcVal.IsNullish() {
		return
	}
	svg, err := resolveSVG(b.baseDir, b.cache, srcVal)
	if err != nil {
		b.fail(err)
		return
	}
	el := ui.Icon(svg)
	b.applyElementProps(el, props)
}

func (b *frameBridge) mountPath(props *engine.Object) {
	el := ui.Box()
	if props == nil {
		return
	}
	b.applyElementProps(el, props)
	dVal, ok := props.GetOwnDataValue(kD)
	if !ok || !dVal.IsString() {
		return
	}
	path, err := ui.ParsePath(dVal.AsString().GoString())
	if err != nil {
		b.fail(fmt.Errorf("<Path d=...>: %w", err))
		return
	}
	applyPathOpts(b.r, path, engine.ObjectValue(props))

	var fillColor s.Color
	var fillGrad ui.Gradient
	hasFill := false
	if fv, ok := props.GetOwnDataValue(kFill); ok && !fv.IsNullish() {
		if g, ok := extractGradient(fv); ok {
			fillGrad = g
			hasFill = true
		} else if c, err := parseColorVal(fv); err == nil {
			fillColor = c
			hasFill = true
		}
	}

	var strokeColor s.Color
	var strokeGrad ui.Gradient
	hasStroke := false
	strokeW := float32(getOptFloat(props, kStrokeWidth, 2))
	if sv, ok := props.GetOwnDataValue(kStroke); ok && !sv.IsNullish() {
		if g, ok := extractGradient(sv); ok {
			strokeGrad = g
			hasStroke = true
		} else if c, err := parseColorVal(sv); err == nil {
			strokeColor = c
			hasStroke = true
		}
	}

	el.Draw(func(p *ui.Painter, rect ui.Rect) {
		p.Transform(ui.Translation(rect.X, rect.Y), func() {
			if hasFill {
				if fillGrad != nil {
					paintPathGrad(p, path, fillGrad)
				} else {
					p.FillPath(path, fillColor)
				}
			}
			if hasStroke && strokeW > 0 {
				if strokeGrad != nil {
					switch gg := strokeGrad.(type) {
					case ui.LinearGradient:
						p.StrokePathGradient(path, strokeW, gg)
					case ui.ConicGradient:
						p.StrokePathConicGradient(path, strokeW, gg)
					}
				} else {
					p.StrokePath(path, strokeW, strokeColor)
				}
			}
		})
	})
}

func (b *frameBridge) mountCanvas(props *engine.Object) {
	el := ui.Box()
	if props == nil {
		return
	}
	b.applyElementProps(el, props)
	drawVal, ok := props.GetOwnDataValue(kDraw)
	if !ok || !engine.IsCallable(drawVal) {
		return
	}
	fnObj := drawVal.AsObject()
	el.Draw(func(p *ui.Painter, rect ui.Rect) {
		if b.hadErr {
			return
		}
		ctxObj := buildCanvasContext(b.r, p, rect, b.baseDir, b.cache)
		_, err := b.r.CallObject(fnObj, engine.Undefined(), []engine.Value{
			ctxObj,
			engine.NumberValue(float64(rect.W)),
			engine.NumberValue(float64(rect.H)),
		})
		if err != nil {
			b.fail(err)
		}
	})
}

func (b *frameBridge) mountCode(props *engine.Object, children engine.Value) {
	codeText := ""
	langName := ""
	fontSize := float32(16)
	fontFamily := "Menlo, SF Mono, JetBrains Mono, Fira Code, Consolas, monospace"
	lineNumbers := false
	highlighted := map[int]bool{}

	if props != nil {
		if v, ok := props.GetOwnDataValue(kCode); ok && v.IsString() {
			codeText = v.AsString().GoString()
		}
		if v, ok := props.GetOwnDataValue(kLanguage); ok && v.IsString() {
			langName = v.AsString().GoString()
		} else if v, ok := props.GetOwnDataValue(kLang); ok && v.IsString() {
			langName = v.AsString().GoString()
		}
		if v, ok := props.GetOwnDataValue(kFontSize); ok && v.IsNumber() {
			fontSize = float32(v.AsNumber())
		}
		if v, ok := props.GetOwnDataValue(kFont); ok && v.IsString() {
			fontFamily = v.AsString().GoString()
		} else if v, ok := props.GetOwnDataValue(kFontFamily); ok && v.IsString() {
			fontFamily = v.AsString().GoString()
		}
		if v, ok := props.GetOwnDataValue(kLineNumbers); ok {
			lineNumbers = engine.ToBoolean(v)
		}
		if v, ok := props.GetOwnDataValue(kHighlightLines); ok && engine.IsArray(v) {
			if fs, err := extractFloatSlice(b.r, v); err == nil {
				for _, n := range fs {
					highlighted[int(n)] = true
				}
			}
		}
	}
	if codeText == "" {
		codeText = b.collectText(children)
	}
	codeText = strings.TrimRight(codeText, "\n")

	tokLines := tokenizeCodeCached(langName, codeText)
	lineNumW := float32(len(strconv.Itoa(len(tokLines)))*10 + 16)

	el := ui.Column().Style(
		s.Padding(20, 24),
		s.Radius(14),
		s.Background(s.Hex("#0f172a")),
		s.BorderWidth(1),
		s.BorderColor(s.RGBA(148, 163, 184, 0.16)),
		s.Gap(4),
	)
	b.applyElementProps(el, props)

	el.Children(func() {
		for idx, tl := range tokLines {
			line := tl.text
			lineNo := idx + 1
			isHL := highlighted[lineNo]
			row := ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Padding(1, 6),
				s.Radius(4),
				s.When(isHL, s.Background(s.RGBA(56, 189, 248, 0.14))),
			)
			row.Children(func() {
				if lineNumbers {
					ui.Text(strconv.Itoa(lineNo)).Style(
						s.Width(lineNumW),
						s.Font(fontFamily),
						s.FontSize(fontSize*0.88),
						s.TextColor(s.Hex("#475569")),
						s.TextAlign(s.End),
						s.PaddingRight(12),
						s.FontFeatures("tnum"),
					)
				}
				if len(tl.tokens) == 0 || line == "" {
					txt := line
					if txt == "" {
						txt = " "
					}
					ui.Text(txt).Style(
						s.Font(fontFamily),
						s.FontSize(fontSize),
						s.TextColor(s.Hex("#e2e8f0")),
						s.NoWrap(true),
					).PreserveSpaces()
					return
				}
				spans := make([]ui.Span, 0, len(tl.tokens)+1)
				pos := 0
				for _, tok := range tl.tokens {
					end := min(tok.End, len(line))
					if end <= pos {
						continue
					}
					spans = append(spans, ui.Span{
						Text:  line[pos:end],
						Style: s.Of(s.Font(fontFamily), s.FontSize(fontSize), s.TextColor(syntaxTokenColor(tok.Kind))),
					})
					pos = end
				}
				if pos < len(line) {
					spans = append(spans, ui.Span{
						Text:  line[pos:],
						Style: s.Of(s.Font(fontFamily), s.FontSize(fontSize), s.TextColor(s.Hex("#e2e8f0"))),
					})
				}
				if len(spans) == 0 {
					spans = append(spans, ui.Span{
						Text:  " ",
						Style: s.Of(s.Font(fontFamily), s.FontSize(fontSize), s.TextColor(s.Hex("#e2e8f0"))),
					})
				}
				ui.Spans(spans).Style(s.NoWrap(true)).PreserveSpaces()
			})
		}
	})
}

func tokenizeCodeCached(langName, codeText string) []codeLineTokens {
	sum := sha256.Sum256([]byte(langName + "\x00" + codeText))
	shorthandMu.RLock()
	if cached, ok := codeTokCache[sum]; ok {
		shorthandMu.RUnlock()
		return cached
	}
	shorthandMu.RUnlock()

	lang := syntax.LanguageNamed(langName)
	lines := strings.Split(codeText, "\n")
	out := make([]codeLineTokens, len(lines))
	var state uint64
	for i, line := range lines {
		out[i].text = line
		if lang != nil && lang.Tokenizer != nil && line != "" {
			var toks []syntax.Token
			toks, state = lang.Tokenizer.Tokenize(line, state, nil)
			out[i].tokens = toks
		}
	}

	shorthandMu.Lock()
	if len(codeTokCache) > 256 {
		clear(codeTokCache)
	}
	codeTokCache[sum] = out
	shorthandMu.Unlock()
	return out
}

func syntaxTokenColor(k syntax.TokenKind) s.Color {
	switch k {
	case syntax.TokenKeyword:
		return s.Hex("#c084fc")
	case syntax.TokenType:
		return s.Hex("#38bdf8")
	case syntax.TokenFunction:
		return s.Hex("#60a5fa")
	case syntax.TokenString, syntax.TokenEscape:
		return s.Hex("#4ade80")
	case syntax.TokenNumber, syntax.TokenConstant:
		return s.Hex("#fb923c")
	case syntax.TokenComment:
		return s.Hex("#64748b")
	case syntax.TokenOperator, syntax.TokenPunctuation:
		return s.Hex("#94a3b8")
	case syntax.TokenTag:
		return s.Hex("#f472b6")
	case syntax.TokenAttribute, syntax.TokenProperty:
		return s.Hex("#7dd3fc")
	case syntax.TokenMeta:
		return s.Hex("#fbbf24")
	case syntax.TokenInserted:
		return s.Hex("#4ade80")
	case syntax.TokenDeleted, syntax.TokenInvalid:
		return s.Hex("#f87171")
	default:
		return s.Hex("#e2e8f0")
	}
}

func (b *frameBridge) mountMarkdown(props *engine.Object, children engine.Value) {
	content := ""
	if props != nil {
		if v, ok := props.GetOwnDataValue(kContent); ok && v.IsString() {
			content = v.AsString().GoString()
		}
	}
	if content == "" {
		content = b.collectText(children)
	}
	mv := markdown.View(content, nil)
	b.applyElementProps(mv.Element, props)
}

func (b *frameBridge) mountShader(props *engine.Object) {
	el := ui.Box()
	if props == nil {
		return
	}
	b.applyElementProps(el, props)
	srcVal, ok := props.GetOwnDataValue(kSource)
	if !ok || !srcVal.IsString() {
		return
	}
	sh, err := b.cache.CompileShader(srcVal.AsString().GoString())
	if err != nil {
		b.fail(err)
		return
	}
	opts := shader.Options{}
	if uv, ok := props.GetOwnDataValue(kUniforms); ok && uv.IsObject() {
		uo := uv.AsObject()
		keys := uo.OwnEnumerableStringKeys()
		opts.Uniforms = make(map[string]any, len(keys))
		for _, k := range keys {
			val, ok := uo.GetOwnDataValue(k)
			if !ok {
				continue
			}
			name := k.String().GoString()
			switch {
			case val.IsNumber():
				opts.Uniforms[name] = float32(val.AsNumber())
			case val.IsBool():
				opts.Uniforms[name] = val.AsBool()
			case val.IsString():
				if c, err := color.Parse(val.AsString().GoString()); err == nil {
					opts.Uniforms[name] = c
				}
			case engine.IsArray(val):
				if fs, err := extractFloatSlice(b.r, val); err == nil {
					f32 := make([]float32, len(fs))
					for i, x := range fs {
						f32[i] = float32(x)
					}
					opts.Uniforms[name] = f32
				}
			}
		}
	}
	if rv, ok := props.GetOwnDataValue(kRadius); ok && rv.IsNumber() {
		opts.Radius = float32(rv.AsNumber())
	} else if rv, ok := props.GetOwnDataValue(kBorderRadius); ok && rv.IsNumber() {
		opts.Radius = float32(rv.AsNumber())
	}
	el.Draw(func(p *ui.Painter, rect ui.Rect) {
		sh.Draw(p, rect, opts)
	})
}

func (b *frameBridge) collectText(v engine.Value) string {
	if v.IsNullish() || v.IsBool() {
		return ""
	}
	if v.IsString() {
		return v.AsString().GoString()
	}
	if v.IsNumber() {
		return strconv.FormatFloat(v.AsNumber(), 'f', -1, 64)
	}
	if engine.IsArray(v) {
		arr := v.AsObject()
		var sb strings.Builder
		n := arr.ArrayLength()
		for i := uint32(0); i < n; i++ {
			elem, err := arr.GetIndex(b.r, i)
			if err == nil {
				sb.WriteString(b.collectText(elem))
			}
		}
		return sb.String()
	}
	if sVal, err := b.r.ToString(v); err == nil {
		return sVal.GoString()
	}
	return ""
}

func (b *frameBridge) propOrChildString(props *engine.Object, key engine.PropertyKey, children engine.Value) string {
	if props != nil {
		if v, ok := props.GetOwnDataValue(key); ok && v.IsString() {
			return v.AsString().GoString()
		}
	}
	return b.collectText(children)
}

// applyElementProps applies style & visual attributes from props (and nested `style` prop)
// reusing b.attrsBuf to avoid per-element slice allocations.
func (b *frameBridge) applyElementProps(el ui.Element, props *engine.Object) {
	if props == nil {
		return
	}
	base := len(b.attrsBuf)
	// Apply nested `style` object (or array of style objects) first, so top-level props override.
	if sv, ok := props.GetOwnDataValue(kStyle); ok && !sv.IsNullish() {
		if engine.IsArray(sv) {
			arr := sv.AsObject()
			n := arr.ArrayLength()
			for i := uint32(0); i < n; i++ {
				if item, err := arr.GetIndex(b.r, i); err == nil && item.IsObject() {
					b.collectStyleAttrs(el, item.AsObject(), &b.attrsBuf)
				}
			}
		} else if sv.IsObject() {
			b.collectStyleAttrs(el, sv.AsObject(), &b.attrsBuf)
		}
	}
	b.collectStyleAttrs(el, props, &b.attrsBuf)
	if len(b.attrsBuf) > base {
		el.Style(b.attrsBuf[base:]...)
		b.attrsBuf = b.attrsBuf[:base]
	}
}

func isNonStyleKey(k engine.PropertyKey) bool {
	switch k {
	case kChildren, kStyle, kKey, kSrc, kFit, kObjectPosition, kGrayscale,
		kD, kFill, kStroke, kStrokeWidth, kStrokeCap, kStrokeJoin, kDash, kDashOffset, kTrim, kFillRule,
		kDraw, kCode, kLanguage, kLang, kHighlightLines, kLineNumbers, kContent, kSource, kUniforms,
		kFrom, kDuration, kFrames, kVolume, kStart, kLoop, kValue, kChecked, kLabel, kMin, kMax:
		return true
	}
	return false
}

func (b *frameBridge) shapeEntriesFor(obj *engine.Object) ([]shapeEntry, bool) {
	if obj.IsDictionaryMode() {
		return nil, false
	}
	sh := obj.Shape()
	if sh == nil {
		return nil, false
	}
	if b.shapeCache == nil {
		b.shapeCache = make(map[*engine.Shape][]shapeEntry, 64)
	}
	if entries, ok := b.shapeCache[sh]; ok {
		return entries, true
	}
	keys := obj.OwnEnumerableStringKeys()
	entries := make([]shapeEntry, 0, len(keys))
	for _, k := range keys {
		if isNonStyleKey(k) {
			continue
		}
		if _, isData := obj.GetOwnDataValue(k); isData {
			if slot, _, ok := sh.Lookup(k); ok {
				entries = append(entries, shapeEntry{key: k, slot: slot})
			}
		}
	}
	b.shapeCache[sh] = entries
	return entries, true
}

func (b *frameBridge) collectStyleAttrs(el ui.Element, obj *engine.Object, attrs *[]s.Attr) {
	var originX, originY float32
	hasOrigin := false
	var backdropRadius float32
	var backdropMask *ui.LinearGradient
	hasBackdropBlur := false

	applyKV := func(k engine.PropertyKey, v engine.Value) {
		if v.IsNullish() {
			return
		}

		switch k {
		// Sizing
		case kWidth:
			if l, ok := parseLength(v); ok {
				*attrs = append(*attrs, s.Width(l))
			}
		case kHeight:
			if l, ok := parseLength(v); ok {
				*attrs = append(*attrs, s.Height(l))
			}
		case kSize:
			if l, ok := parseLength(v); ok {
				*attrs = append(*attrs, s.Size(l))
			}
		case kMinWidth:
			if l, ok := parseLength(v); ok {
				*attrs = append(*attrs, s.MinWidth(l))
			}
		case kMinHeight:
			if l, ok := parseLength(v); ok {
				*attrs = append(*attrs, s.MinHeight(l))
			}
		case kMaxWidth:
			if l, ok := parseLength(v); ok {
				*attrs = append(*attrs, s.MaxWidth(l))
			}
		case kMaxHeight:
			if l, ok := parseLength(v); ok {
				*attrs = append(*attrs, s.MaxHeight(l))
			}
		case kAspectRatio:
			if v.IsNumber() {
				*attrs = append(*attrs, s.AspectRatio(float32(v.AsNumber())))
			}

		// Padding & Margin & Gap
		case kPadding:
			if edges, ok := b.parseEdges(v); ok {
				*attrs = append(*attrs, s.Padding(edges))
			}
		case kPaddingX:
			if v.IsNumber() {
				*attrs = append(*attrs, s.PaddingX(float32(v.AsNumber())))
			}
		case kPaddingY:
			if v.IsNumber() {
				*attrs = append(*attrs, s.PaddingY(float32(v.AsNumber())))
			}
		case kPaddingTop:
			if v.IsNumber() {
				*attrs = append(*attrs, s.PaddingTop(float32(v.AsNumber())))
			}
		case kPaddingRight:
			if v.IsNumber() {
				*attrs = append(*attrs, s.PaddingRight(float32(v.AsNumber())))
			}
		case kPaddingBottom:
			if v.IsNumber() {
				*attrs = append(*attrs, s.PaddingBottom(float32(v.AsNumber())))
			}
		case kPaddingLeft:
			if v.IsNumber() {
				*attrs = append(*attrs, s.PaddingLeft(float32(v.AsNumber())))
			}
		case kMargin:
			if v.IsString() && strings.EqualFold(v.AsString().GoString(), "auto") {
				*attrs = append(*attrs, s.Margin(s.AutoMargin))
			} else if edges, ok := b.parseEdges(v); ok {
				*attrs = append(*attrs, s.Margin(edges))
			}
		case kMarginX:
			if v.IsString() && strings.EqualFold(v.AsString().GoString(), "auto") {
				*attrs = append(*attrs, s.MarginX(s.AutoMargin))
			} else if v.IsNumber() {
				*attrs = append(*attrs, s.MarginX(float32(v.AsNumber())))
			}
		case kMarginY:
			if v.IsString() && strings.EqualFold(v.AsString().GoString(), "auto") {
				*attrs = append(*attrs, s.MarginY(s.AutoMargin))
			} else if v.IsNumber() {
				*attrs = append(*attrs, s.MarginY(float32(v.AsNumber())))
			}
		case kMarginTop:
			if v.IsNumber() {
				*attrs = append(*attrs, s.MarginTop(float32(v.AsNumber())))
			}
		case kMarginRight:
			if v.IsNumber() {
				*attrs = append(*attrs, s.MarginRight(float32(v.AsNumber())))
			}
		case kMarginBottom:
			if v.IsNumber() {
				*attrs = append(*attrs, s.MarginBottom(float32(v.AsNumber())))
			}
		case kMarginLeft:
			if v.IsNumber() {
				*attrs = append(*attrs, s.MarginLeft(float32(v.AsNumber())))
			}
		case kGap:
			if v.IsNumber() {
				*attrs = append(*attrs, s.Gap(float32(v.AsNumber())))
			}
		case kGapX:
			if v.IsNumber() {
				*attrs = append(*attrs, s.GapX(float32(v.AsNumber())))
			}
		case kGapY:
			if v.IsNumber() {
				*attrs = append(*attrs, s.GapY(float32(v.AsNumber())))
			}

		// Flex & Layout
		case kDirection:
			if v.IsString() {
				switch strings.ToLower(v.AsString().GoString()) {
				case "row", "horizontal":
					*attrs = append(*attrs, s.Direction(s.Horizontal))
				case "column", "vertical":
					*attrs = append(*attrs, s.Direction(s.Vertical))
				case "stack", "stacked":
					*attrs = append(*attrs, s.Direction(s.Stacked))
				}
			}
		case kReverse:
			*attrs = append(*attrs, s.Reverse(engine.ToBoolean(v)))
		case kWrap:
			if v.IsString() && strings.EqualFold(v.AsString().GoString(), "wrap-reverse") {
				*attrs = append(*attrs, s.WrapReverse(true))
			} else {
				*attrs = append(*attrs, s.Wrap(engine.ToBoolean(v)))
			}
		case kGrow:
			if v.IsNumber() {
				*attrs = append(*attrs, s.Grow(float32(v.AsNumber())))
			} else if engine.ToBoolean(v) {
				*attrs = append(*attrs, s.Grow(1))
			}
		case kShrink:
			if v.IsNumber() {
				*attrs = append(*attrs, s.Shrink(float32(v.AsNumber())))
			}
		case kBasis:
			if l, ok := parseLength(v); ok {
				*attrs = append(*attrs, s.Basis(l))
			}
		case kOrder:
			if v.IsNumber() {
				*attrs = append(*attrs, s.Order(int(v.AsNumber())))
			}
		case kAlign, kAlignItems:
			if al, ok := parseAlignment(v); ok {
				*attrs = append(*attrs, s.Align(al))
			}
		case kJustify, kJustifyContent:
			if al, ok := parseAlignment(v); ok {
				*attrs = append(*attrs, s.Justify(al))
			}
		case kAlignSelf:
			if al, ok := parseAlignment(v); ok {
				*attrs = append(*attrs, s.AlignSelf(al))
			}
		case kAlignContent:
			if al, ok := parseAlignment(v); ok {
				*attrs = append(*attrs, s.AlignContent(al))
			}
		case kJustifyItems:
			if al, ok := parseAlignment(v); ok {
				*attrs = append(*attrs, s.JustifyItems(al))
			}
		case kJustifySelf:
			if al, ok := parseAlignment(v); ok {
				*attrs = append(*attrs, s.JustifySelf(al))
			}

		// Grid
		case kColumns:
			if tl, ok := b.parseTrackList(v); ok {
				*attrs = append(*attrs, s.Columns(tl))
			}
		case kRows:
			if tl, ok := b.parseTrackList(v); ok {
				*attrs = append(*attrs, s.Rows(tl))
			}
		case kColSpan:
			if v.IsNumber() {
				*attrs = append(*attrs, s.ColumnSpan(int(v.AsNumber())))
			}
		case kRowSpan:
			if v.IsNumber() {
				*attrs = append(*attrs, s.RowSpan(int(v.AsNumber())))
			}
		case kColStart:
			if v.IsNumber() {
				*attrs = append(*attrs, s.ColumnStart(int(v.AsNumber())))
			}
		case kRowStart:
			if v.IsNumber() {
				*attrs = append(*attrs, s.RowStart(int(v.AsNumber())))
			}

		// Positioning
		case kPosition:
			if v.IsString() {
				switch strings.ToLower(v.AsString().GoString()) {
				case "absolute":
					*attrs = append(*attrs, s.Position(s.Absolute))
				case "relative":
					*attrs = append(*attrs, s.Position(s.Relative))
				case "sticky":
					*attrs = append(*attrs, s.Position(s.Sticky))
				}
			}
		case kTop:
			if l, ok := parseInsetLength(v); ok {
				*attrs = append(*attrs, s.Top(l))
			}
		case kRight:
			if l, ok := parseInsetLength(v); ok {
				*attrs = append(*attrs, s.Right(l))
			}
		case kBottom:
			if l, ok := parseInsetLength(v); ok {
				*attrs = append(*attrs, s.Bottom(l))
			}
		case kLeft:
			if l, ok := parseInsetLength(v); ok {
				*attrs = append(*attrs, s.Left(l))
			}
		case kInset:
			if v.IsNumber() {
				val := s.Offset(float32(v.AsNumber()))
				*attrs = append(*attrs, s.Top(val), s.Right(val), s.Bottom(val), s.Left(val))
			}
		case kZIndex:
			if v.IsNumber() {
				*attrs = append(*attrs, s.ZIndex(int(v.AsNumber())))
			}

		// Background, Gradients, Borders, Radius, Shadows
		case kBackground, kBg, kBackgroundColor:
			if g, ok := extractGradient(v); ok {
				*attrs = append(*attrs, ui.GradientFill(g))
			} else if v.IsString() {
				raw := v.AsString().GoString()
				if g, ok := parseCSSLinearGradient(raw); ok {
					*attrs = append(*attrs, ui.GradientFill(g))
				} else if c, err := color.Parse(raw); err == nil {
					*attrs = append(*attrs, s.Background(c))
				}
			}
		case kGradient:
			if g, ok := extractGradient(v); ok {
				*attrs = append(*attrs, ui.GradientFill(g))
			} else if v.IsString() {
				if g, ok := parseCSSLinearGradient(v.AsString().GoString()); ok {
					*attrs = append(*attrs, ui.GradientFill(g))
				}
			}
		case kBorderGradient:
			if g, ok := extractGradient(v); ok {
				*attrs = append(*attrs, ui.BorderGradient(g))
			}
		case kBorder:
			if v.IsString() {
				if bw, bs, bc, ok := parseBorderShorthand(v.AsString().GoString()); ok {
					*attrs = append(*attrs, s.BorderWidth(bw), s.BorderStyle(bs), s.BorderColor(bc))
				}
			}
		case kBorderWidth:
			if edges, ok := b.parseEdges(v); ok {
				*attrs = append(*attrs, s.BorderWidth(edges))
			}
		case kBorderColor:
			if v.IsString() {
				if c, err := color.Parse(v.AsString().GoString()); err == nil {
					*attrs = append(*attrs, s.BorderColor(c))
				}
			}
		case kBorderStyle:
			if v.IsString() {
				if strings.EqualFold(v.AsString().GoString(), "dashed") {
					*attrs = append(*attrs, s.BorderStyle(s.Dashed))
				} else {
					*attrs = append(*attrs, s.BorderStyle(s.Solid))
				}
			}
		case kRadius, kBorderRadius:
			if v.IsNumber() {
				*attrs = append(*attrs, s.Radius(float32(v.AsNumber())))
			} else if engine.IsArray(v) {
				var buf [4]float64
				if fs, err := extractFloatSliceInto(b.r, v, buf[:0]); err == nil && len(fs) > 0 {
					switch len(fs) {
					case 1:
						*attrs = append(*attrs, s.Radius(float32(fs[0])))
					case 2:
						*attrs = append(*attrs, s.Radius(float32(fs[0]), float32(fs[1])))
					case 3:
						*attrs = append(*attrs, s.Radius(float32(fs[0]), float32(fs[1]), float32(fs[2])))
					default:
						*attrs = append(*attrs, s.Radius(float32(fs[0]), float32(fs[1]), float32(fs[2]), float32(fs[3])))
					}
				}
			}
		case kShadow, kBoxShadow:
			if shs := b.parseShadows(v); len(shs) > 0 {
				*attrs = append(*attrs, s.Shadow(shs))
			}

		// Transforms (2D & 3D)
		case kX, kTranslateX:
			if v.IsNumber() {
				*attrs = append(*attrs, s.X(float32(v.AsNumber())))
			}
		case kY, kTranslateY:
			if v.IsNumber() {
				*attrs = append(*attrs, s.Y(float32(v.AsNumber())))
			}
		case kZ, kTranslateZ:
			if v.IsNumber() {
				*attrs = append(*attrs, s.TranslateZ(float32(v.AsNumber())))
			}
		case kScale:
			if v.IsNumber() {
				*attrs = append(*attrs, s.Scale(float32(v.AsNumber())))
			}
		case kScaleX:
			if v.IsNumber() {
				*attrs = append(*attrs, s.ScaleX(float32(v.AsNumber())))
			}
		case kScaleY:
			if v.IsNumber() {
				*attrs = append(*attrs, s.ScaleY(float32(v.AsNumber())))
			}
		case kRotate:
			if v.IsNumber() {
				*attrs = append(*attrs, s.Rotate(float32(v.AsNumber())))
			}
		case kRotateX:
			if v.IsNumber() {
				*attrs = append(*attrs, s.RotateX(float32(v.AsNumber())))
			}
		case kRotateY:
			if v.IsNumber() {
				*attrs = append(*attrs, s.RotateY(float32(v.AsNumber())))
			}
		case kSkewX:
			if v.IsNumber() {
				*attrs = append(*attrs, s.Skew(float32(v.AsNumber()), 0))
			}
		case kSkewY:
			if v.IsNumber() {
				*attrs = append(*attrs, s.Skew(0, float32(v.AsNumber())))
			}
		case kPerspective:
			if v.IsNumber() {
				*attrs = append(*attrs, s.Perspective(float32(v.AsNumber())))
			}
		case kOriginX:
			if v.IsNumber() {
				originX = float32(v.AsNumber())
				hasOrigin = true
			}
		case kOriginY:
			if v.IsNumber() {
				originY = float32(v.AsNumber())
				hasOrigin = true
			}
		case kOrigin:
			pt := parsePoint(b.r, v)
			*attrs = append(*attrs, s.Origin(pt.X, pt.Y))
		case kBackfaceHidden:
			*attrs = append(*attrs, s.BackfaceHidden(engine.ToBoolean(v)))
		case kTransforms:
			if ts := b.parseTransformList(v); len(ts) > 0 {
				*attrs = append(*attrs, ui.Transforms(ts))
			}

		// Visual Effects & Clipping
		case kOpacity:
			if v.IsNumber() {
				*attrs = append(*attrs, s.Opacity(float32(v.AsNumber())))
			}
		case kOverflow:
			if v.IsString() {
				switch strings.ToLower(v.AsString().GoString()) {
				case "clip", "hidden":
					*attrs = append(*attrs, s.Overflow(s.Clip))
				case "clip-x":
					*attrs = append(*attrs, s.Overflow(s.ClipX))
				case "clip-y":
					*attrs = append(*attrs, s.Overflow(s.ClipY))
				case "visible":
					*attrs = append(*attrs, s.Overflow(s.Visible))
				}
			}
		case kClipInset:
			if v.IsObject() {
				co := v.AsObject()
				ins := s.Inset{
					Top:     float32(getOptFloat(co, kTop, 0)),
					Right:   float32(getOptFloat(co, kRight, 0)),
					Bottom:  float32(getOptFloat(co, kBottom, 0)),
					Left:    float32(getOptFloat(co, kLeft, 0)),
					Radius:  float32(getOptFloat(co, kRadius, 0)),
					Percent: false,
				}
				if pv, ok := co.GetOwnDataValue(kPercent); ok {
					ins.Percent = engine.ToBoolean(pv)
				}
				*attrs = append(*attrs, s.ClipInset(ins))
			}
		case kBlur:
			if v.IsNumber() && v.AsNumber() > 0 {
				*attrs = append(*attrs, s.Blur(float32(v.AsNumber())))
			}
		case kBackdropBlur:
			if v.IsNumber() && v.AsNumber() > 0 {
				backdropRadius = float32(v.AsNumber())
				hasBackdropBlur = true
			}
		case kBackdropBlurMask:
			if g, ok := extractGradient(v); ok {
				if lg, ok := g.(ui.LinearGradient); ok {
					backdropMask = &lg
				}
			}
		case kGlass:
			if v.IsBool() && v.AsBool() {
				el.Material(glass.Glass{})
			} else if v.IsObject() {
				goObj := v.AsObject()
				g := glass.Glass{}
				if tv, ok := goObj.GetOwnDataValue(kTint); ok && tv.IsString() {
					if c, err := color.Parse(tv.AsString().GoString()); err == nil {
						g.Tint = c
					}
				}
				if cv, ok := goObj.GetOwnDataValue(kClarity); ok && cv.IsNumber() {
					g.Clarity = float32(cv.AsNumber())
				}
				if sv, ok := goObj.GetOwnDataValue(kGlassStyle); ok && sv.IsString() {
					if strings.EqualFold(sv.AsString().GoString(), "clear") {
						g.Style = glass.Clear
					}
				}
				el.Material(g)
			}
		case kMask:
			if g, ok := extractGradient(v); ok {
				el.Mask(ui.Mask{Image: g})
			}
		case kHidden:
			if engine.ToBoolean(v) {
				el.Hidden(true)
			}
		case kInvisible:
			if engine.ToBoolean(v) {
				*attrs = append(*attrs, s.Invisible(true))
			}
		case kCache:
			if engine.ToBoolean(v) {
				el.Cache()
			}

		// Typography
		case kFont, kFontFamily:
			if v.IsString() {
				*attrs = append(*attrs, s.Font(v.AsString().GoString()))
			}
		case kFontSize:
			if v.IsNumber() {
				*attrs = append(*attrs, s.FontSize(float32(v.AsNumber())))
			}
		case kFontWeight:
			*attrs = append(*attrs, s.FontWeight(parseFontWeight(v)))
		case kItalic:
			*attrs = append(*attrs, s.Italic(engine.ToBoolean(v)))
		case kColor, kTextColor:
			if v.IsString() {
				if c, err := color.Parse(v.AsString().GoString()); err == nil {
					*attrs = append(*attrs, s.TextColor(c))
				}
			}
		case kTextBackground:
			if v.IsString() {
				if c, err := color.Parse(v.AsString().GoString()); err == nil {
					*attrs = append(*attrs, s.TextBackground(c))
				}
			}
		case kTextAlign:
			if v.IsString() {
				switch strings.ToLower(v.AsString().GoString()) {
				case "left", "start":
					*attrs = append(*attrs, s.TextAlign(s.Start))
				case "center":
					*attrs = append(*attrs, s.TextAlign(s.Center))
				case "right", "end":
					*attrs = append(*attrs, s.TextAlign(s.End))
				}
			}
		case kLineHeight:
			if v.IsNumber() {
				*attrs = append(*attrs, s.LineHeight(float32(v.AsNumber())))
			}
		case kFixedLineHeight:
			if v.IsNumber() {
				*attrs = append(*attrs, s.FixedLineHeight(float32(v.AsNumber())))
			}
		case kLetterSpacing:
			if v.IsNumber() {
				*attrs = append(*attrs, s.LetterSpacing(float32(v.AsNumber())))
			}
		case kMaxLines:
			if v.IsNumber() {
				*attrs = append(*attrs, s.MaxLines(int(v.AsNumber())))
			}
		case kNoWrap:
			*attrs = append(*attrs, s.NoWrap(engine.ToBoolean(v)))
		case kSingleLine:
			*attrs = append(*attrs, s.SingleLine(engine.ToBoolean(v)))
		case kEllipsis:
			if v.IsString() {
				*attrs = append(*attrs, s.Ellipsis(v.AsString().GoString()))
			} else if engine.ToBoolean(v) {
				*attrs = append(*attrs, s.Ellipsis("…"))
			}
		case kBalance:
			*attrs = append(*attrs, s.Balance(engine.ToBoolean(v)))
		case kUnderline:
			*attrs = append(*attrs, s.Underline(engine.ToBoolean(v)))
		case kStrikethrough:
			*attrs = append(*attrs, s.Strikethrough(engine.ToBoolean(v)))
		case kFontFeatures:
			if v.IsString() {
				*attrs = append(*attrs, s.FontFeatures(v.AsString().GoString()))
			}
		case kTextShadow:
			if v.IsObject() {
				to := v.AsObject()
				ox := float32(getOptFloat(to, kX, 0))
				oy := float32(getOptFloat(to, kY, 2))
				bl := float32(getOptFloat(to, kBlur, 4))
				c := s.RGBA(0, 0, 0, 0.5)
				if cv, ok := to.GetOwnDataValue(kColor); ok && cv.IsString() {
					if parsed, err := color.Parse(cv.AsString().GoString()); err == nil {
						c = parsed
					}
				}
				*attrs = append(*attrs, ui.TextShadow(ox, oy, bl, c))
			}
		case kTextStroke:
			if v.IsObject() {
				to := v.AsObject()
				w := float32(getOptFloat(to, kWidth, 1))
				c := s.RGB(0, 0, 0)
				if cv, ok := to.GetOwnDataValue(kColor); ok && cv.IsString() {
					if parsed, err := color.Parse(cv.AsString().GoString()); err == nil {
						c = parsed
					}
				}
				*attrs = append(*attrs, ui.TextStroke(w, c))
			}
		}
	}

	if entries, ok := b.shapeEntriesFor(obj); ok {
		for _, e := range entries {
			applyKV(e.key, obj.Slot(e.slot))
		}
	} else {
		for _, k := range obj.OwnEnumerableStringKeys() {
			if isNonStyleKey(k) {
				continue
			}
			if v, ok := obj.GetOwnDataValue(k); ok {
				applyKV(k, v)
			}
		}
	}

	if hasOrigin {
		*attrs = append(*attrs, s.Origin(originX, originY))
	}
	if hasBackdropBlur {
		el.Material(glass.Blur{Radius: backdropRadius, Mask: backdropMask})
	}
}

func (b *frameBridge) parseEdges(v engine.Value) (s.Edges, bool) {
	if v.IsNumber() {
		f := float32(v.AsNumber())
		return s.Pad(f), true
	}
	if engine.IsArray(v) {
		var buf [4]float64
		fs, err := extractFloatSliceInto(b.r, v, buf[:0])
		if err != nil || len(fs) == 0 {
			return s.Edges{}, false
		}
		switch len(fs) {
		case 1:
			return s.Pad(float32(fs[0])), true
		case 2:
			return s.Pad(float32(fs[0]), float32(fs[1])), true
		case 3:
			return s.Pad(float32(fs[0]), float32(fs[1]), float32(fs[2])), true
		default:
			return s.Pad(float32(fs[0]), float32(fs[1]), float32(fs[2]), float32(fs[3])), true
		}
	}
	return s.Edges{}, false
}

func (b *frameBridge) parseTrackList(v engine.Value) (s.TrackList, bool) {
	if v.IsNumber() {
		n := int(v.AsNumber())
		if n > 0 {
			return s.Repeat(n, s.Fr(1)), true
		}
		return s.TrackList{}, false
	}
	if v.IsString() {
		fields := strings.Fields(v.AsString().GoString())
		if len(fields) == 0 {
			return s.TrackList{}, false
		}
		tracks := make([]s.Track, 0, len(fields))
		for _, tok := range fields {
			if strings.HasSuffix(tok, "fr") {
				if f, err := strconv.ParseFloat(strings.TrimSuffix(tok, "fr"), 32); err == nil {
					tracks = append(tracks, s.Fr(float32(f)))
				}
			} else if strings.HasSuffix(tok, "%") {
				if f, err := strconv.ParseFloat(strings.TrimSuffix(tok, "%"), 32); err == nil {
					tracks = append(tracks, s.PercentTrack(float32(f)))
				}
			} else if tok == "auto" {
				tracks = append(tracks, s.FitContent())
			} else {
				trimmed := strings.TrimSuffix(tok, "px")
				if f, err := strconv.ParseFloat(trimmed, 32); err == nil {
					tracks = append(tracks, s.Fixed(float32(f)))
				}
			}
		}
		if len(tracks) > 0 {
			return s.Tracks(tracks...), true
		}
	}
	if engine.IsArray(v) {
		if fs, err := extractFloatSlice(b.r, v); err == nil && len(fs) > 0 {
			tracks := make([]s.Track, len(fs))
			for i, f := range fs {
				tracks[i] = s.Fr(float32(f))
			}
			return s.Tracks(tracks...), true
		}
	}
	return s.TrackList{}, false
}

func (b *frameBridge) parseShadows(v engine.Value) []s.BoxShadow {
	if v.IsString() {
		if sh, ok := parseBoxShadowString(v.AsString().GoString()); ok {
			return []s.BoxShadow{sh}
		}
		return nil
	}
	if engine.IsArray(v) {
		arr := v.AsObject()
		n := arr.ArrayLength()
		out := make([]s.BoxShadow, 0, n)
		for i := uint32(0); i < n; i++ {
			if item, err := arr.GetIndex(b.r, i); err == nil {
				out = append(out, b.parseShadows(item)...)
			}
		}
		return out
	}
	if v.IsObject() {
		o := v.AsObject()
		sh := s.BoxShadow{
			X:      float32(getOptFloat(o, kX, 0)),
			Y:      float32(getOptFloat(o, kY, 8)),
			Blur:   float32(getOptFloat(o, kBlur, 24)),
			Spread: float32(getOptFloat(o, kSpread, 0)),
			Color:  s.RGBA(0, 0, 0, 0.35),
		}
		if cv, ok := o.GetOwnDataValue(kColor); ok && cv.IsString() {
			if c, err := color.Parse(cv.AsString().GoString()); err == nil {
				sh.Color = c
			}
		}
		if iv, ok := o.GetOwnDataValue(kInset); ok {
			sh.Inset = engine.ToBoolean(iv)
		}
		return []s.BoxShadow{sh}
	}
	return nil
}

func (b *frameBridge) parseTransformList(v engine.Value) []s.Transform {
	if !engine.IsArray(v) {
		return nil
	}
	arr := v.AsObject()
	n := arr.ArrayLength()
	out := make([]s.Transform, 0, n)
	for i := uint32(0); i < n; i++ {
		item, err := arr.GetIndex(b.r, i)
		if err != nil || !item.IsObject() {
			continue
		}
		o := item.AsObject()
		tr := s.Transform{
			X:           float32(getOptFloat(o, kX, 0)),
			Y:           float32(getOptFloat(o, kY, 0)),
			Z:           float32(getOptFloat(o, kZ, 0)),
			Scale:       float32(getOptFloat(o, kScale, 0)),
			ScaleX:      float32(getOptFloat(o, kScaleX, 0)),
			ScaleY:      float32(getOptFloat(o, kScaleY, 0)),
			Rotate:      float32(getOptFloat(o, kRotate, 0)),
			RotateX:     float32(getOptFloat(o, kRotateX, 0)),
			RotateY:     float32(getOptFloat(o, kRotateY, 0)),
			SkewX:       float32(getOptFloat(o, kSkewX, 0)),
			SkewY:       float32(getOptFloat(o, kSkewY, 0)),
			Perspective: float32(getOptFloat(o, kPerspective, 0)),
		}
		if ox, ok := o.GetOwnDataValue(kOriginX); ok && ox.IsNumber() {
			tr.OriginX = s.Frac(float32(ox.AsNumber()))
		}
		if oy, ok := o.GetOwnDataValue(kOriginY); ok && oy.IsNumber() {
			tr.OriginY = s.Frac(float32(oy.AsNumber()))
		}
		out = append(out, tr)
	}
	return out
}

func extractGradient(v engine.Value) (ui.Gradient, bool) {
	if !v.IsObject() {
		return nil, false
	}
	gh, ok := v.AsObject().Internal().(gradientHandle)
	return gh.grad, ok
}

func parseLength(v engine.Value) (s.Length, bool) {
	if v.IsNumber() {
		return s.Px(float32(v.AsNumber())), true
	}
	if v.IsString() {
		str := strings.TrimSpace(strings.ToLower(v.AsString().GoString()))
		switch str {
		case "fill", "100%":
			return s.Fill, true
		case "auto":
			return s.Auto, true
		case "fit", "fit-content":
			return s.Fit, true
		case "min-content":
			return s.MinContent, true
		case "max-content":
			return s.MaxContent, true
		}
		if strings.HasSuffix(str, "%") {
			if f, err := strconv.ParseFloat(strings.TrimSuffix(str, "%"), 32); err == nil {
				return s.Percent(float32(f)), true
			}
		}
		if strings.HasSuffix(str, "px") {
			if f, err := strconv.ParseFloat(strings.TrimSuffix(str, "px"), 32); err == nil {
				return s.Px(float32(f)), true
			}
		}
	}
	return s.Auto, false
}

func parseInsetLength(v engine.Value) (s.Length, bool) {
	if v.IsNumber() {
		return s.Offset(float32(v.AsNumber())), true
	}
	return parseLength(v)
}

func parseAlignment(v engine.Value) (s.Alignment, bool) {
	if !v.IsString() {
		return 0, false
	}
	switch strings.ToLower(v.AsString().GoString()) {
	case "start", "flex-start", "left", "top":
		return s.Start, true
	case "center":
		return s.Center, true
	case "end", "flex-end", "right", "bottom":
		return s.End, true
	case "stretch":
		return s.Stretch, true
	case "between", "space-between":
		return s.SpaceBetween, true
	case "around", "space-around":
		return s.SpaceAround, true
	case "evenly", "space-evenly":
		return s.SpaceEvenly, true
	case "baseline":
		return s.Baseline, true
	default:
		return 0, false
	}
}

func parseFontWeight(v engine.Value) s.Weight {
	if v.IsNumber() {
		return s.Weight(int(v.AsNumber()))
	}
	if v.IsString() {
		switch strings.ToLower(v.AsString().GoString()) {
		case "thin":
			return s.Thin
		case "light":
			return s.Light
		case "regular", "normal":
			return s.Regular
		case "medium":
			return s.Medium
		case "semibold", "semi-bold":
			return s.Semibold
		case "bold":
			return s.Bold
		case "black", "extrabold":
			return s.Black
		}
	}
	return s.Regular
}

func parseImageFit(v engine.Value) ui.Fit {
	if !v.IsString() {
		return ui.Contain
	}
	switch strings.ToLower(v.AsString().GoString()) {
	case "cover":
		return ui.Cover
	case "fill":
		return ui.FillBox
	case "scale-down", "scaledown":
		return ui.ScaleDown
	case "none", "natural":
		return ui.NaturalSize
	default:
		return ui.Contain
	}
}

func parseBorderShorthand(raw string) (float32, s.LineStyle, s.Color, bool) {
	shorthandMu.RLock()
	if cached, ok := borderCache[raw]; ok {
		shorthandMu.RUnlock()
		return cached.w, cached.bs, cached.c, cached.ok
	}
	shorthandMu.RUnlock()

	fields := strings.Fields(raw)
	if len(fields) < 2 {
		return 0, s.Solid, s.Color{}, false
	}
	wStr := strings.TrimSuffix(fields[0], "px")
	w, err := strconv.ParseFloat(wStr, 32)
	if err != nil {
		return 0, s.Solid, s.Color{}, false
	}
	bs := s.Solid
	colorStart := 1
	if strings.EqualFold(fields[1], "solid") {
		colorStart = 2
	} else if strings.EqualFold(fields[1], "dashed") {
		bs = s.Dashed
		colorStart = 2
	}
	if colorStart >= len(fields) {
		return 0, s.Solid, s.Color{}, false
	}
	c, err := color.Parse(strings.Join(fields[colorStart:], " "))
	if err != nil {
		return 0, s.Solid, s.Color{}, false
	}
	res := borderParsed{w: float32(w), bs: bs, c: c, ok: true}
	shorthandMu.Lock()
	if len(borderCache) > 512 {
		clear(borderCache)
	}
	borderCache[raw] = res
	shorthandMu.Unlock()
	return res.w, res.bs, res.c, true
}

func parseBoxShadowString(raw string) (s.BoxShadow, bool) {
	shorthandMu.RLock()
	if cached, ok := shadowCache[raw]; ok {
		shorthandMu.RUnlock()
		return cached, true
	}
	shorthandMu.RUnlock()

	orig := raw
	raw = strings.TrimSpace(raw)
	inset := false
	if strings.HasPrefix(strings.ToLower(raw), "inset ") {
		inset = true
		raw = strings.TrimSpace(raw[6:])
	}
	parts := splitTopLevelSpaces(raw)
	var nums []float32
	var colorParts []string
	for _, p := range parts {
		trimmed := strings.TrimSuffix(p, "px")
		if len(colorParts) == 0 {
			if f, err := strconv.ParseFloat(trimmed, 32); err == nil {
				nums = append(nums, float32(f))
				continue
			}
		}
		colorParts = append(colorParts, p)
	}
	if len(nums) < 2 {
		return s.BoxShadow{}, false
	}
	sh := s.BoxShadow{
		X:     nums[0],
		Y:     nums[1],
		Inset: inset,
		Color: s.RGBA(0, 0, 0, 0.35),
	}
	if len(nums) >= 3 {
		sh.Blur = nums[2]
	}
	if len(nums) >= 4 {
		sh.Spread = nums[3]
	}
	if len(colorParts) > 0 {
		if c, err := color.Parse(strings.Join(colorParts, " ")); err == nil {
			sh.Color = c
		}
	}
	shorthandMu.Lock()
	if len(shadowCache) > 512 {
		clear(shadowCache)
	}
	shadowCache[orig] = sh
	shorthandMu.Unlock()
	return sh, true
}

func parseCSSLinearGradient(raw string) (ui.LinearGradient, bool) {
	shorthandMu.RLock()
	if cached, ok := linGradCache[raw]; ok {
		shorthandMu.RUnlock()
		return cached, true
	}
	shorthandMu.RUnlock()

	orig := raw
	trimmed := strings.TrimSpace(raw)
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "linear-gradient(") || !strings.HasSuffix(trimmed, ")") {
		return ui.LinearGradient{}, false
	}
	inner := trimmed[len("linear-gradient(") : len(trimmed)-1]
	parts := splitTopLevelCommas(inner)
	if len(parts) < 2 {
		return ui.LinearGradient{}, false
	}
	g := ui.LinearGradient{Angle: 180, Oklab: true}
	idx := 0
	first := strings.ToLower(strings.TrimSpace(parts[0]))
	if strings.HasSuffix(first, "deg") {
		if a, err := strconv.ParseFloat(strings.TrimSuffix(first, "deg"), 32); err == nil {
			g.Angle = float32(a)
			idx = 1
		}
	} else if strings.HasPrefix(first, "to ") {
		switch strings.TrimSpace(first[3:]) {
		case "top":
			g.Angle = 0
		case "right":
			g.Angle = 90
		case "bottom":
			g.Angle = 180
		case "left":
			g.Angle = 270
		case "top right", "right top":
			g.Angle = 45
		case "bottom right", "right bottom":
			g.Angle = 135
		case "bottom left", "left bottom":
			g.Angle = 225
		case "top left", "left top":
			g.Angle = 315
		}
		idx = 1
	}

	stopParts := parts[idx:]
	if len(stopParts) < 2 {
		return ui.LinearGradient{}, false
	}
	stops := make([]ui.GradientStop, 0, len(stopParts))
	for i, sp := range stopParts {
		toks := splitTopLevelSpaces(strings.TrimSpace(sp))
		if len(toks) == 0 {
			return ui.LinearGradient{}, false
		}
		at := float32(i) / float32(len(stopParts)-1)
		cStr := toks[0]
		if len(toks) >= 2 && strings.HasSuffix(toks[len(toks)-1], "%") {
			if pct, err := strconv.ParseFloat(strings.TrimSuffix(toks[len(toks)-1], "%"), 32); err == nil {
				at = float32(pct / 100)
				cStr = strings.Join(toks[:len(toks)-1], " ")
			}
		} else {
			cStr = strings.Join(toks, " ")
		}
		c, err := color.Parse(cStr)
		if err != nil {
			return ui.LinearGradient{}, false
		}
		stops = append(stops, ui.GradientStop{Color: c, At: at})
	}
	g.Stops = stops
	shorthandMu.Lock()
	if len(linGradCache) > 256 {
		clear(linGradCache)
	}
	linGradCache[orig] = g
	shorthandMu.Unlock()
	return g, true
}

func splitTopLevelCommas(s string) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if start < len(s) {
		out = append(out, strings.TrimSpace(s[start:]))
	}
	return out
}

func splitTopLevelSpaces(s string) []string {
	var out []string
	depth := 0
	start := -1
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '(' {
			if start < 0 {
				start = i
			}
			depth++
		} else if ch == ')' {
			if depth > 0 {
				depth--
			}
		} else if (ch == ' ' || ch == '\t') && depth == 0 {
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

func resolveImageSource(baseDir string, cache *assets.Cache, v engine.Value) (ui.ImageSource, error) {
	if v.IsString() {
		raw := v.AsString().GoString()
		if strings.HasPrefix(strings.TrimSpace(raw), "<svg") {
			_, svg, err := cache.ParseSVGString(raw)
			return svg, err
		}
		resolved := assets.ResolvePath(baseDir, raw)
		if strings.EqualFold(filepathExt(resolved), ".svg") {
			_, svg, err := cache.LoadSVG(resolved)
			return svg, err
		}
		_, bmp, err := cache.LoadBitmap(resolved)
		return bmp, err
	}
	if v.IsObject() {
		o := v.AsObject()
		kindVal, ok1 := o.GetOwnDataValue(kAsset)
		idVal, ok2 := o.GetOwnDataValue(kID)
		if ok1 && ok2 && kindVal.IsString() && idVal.IsNumber() {
			id := uint64(idVal.AsNumber())
			switch kindVal.AsString().GoString() {
			case "image":
				if bmp, ok := cache.Bitmap(id); ok {
					return bmp, nil
				}
			case "svg":
				if svg, ok := cache.SVG(id); ok {
					return svg, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("invalid image source (expected path string or loadImage/loadSVG handle)")
}

func resolveSVG(baseDir string, cache *assets.Cache, v engine.Value) (*ui.SVG, error) {
	if v.IsString() {
		raw := v.AsString().GoString()
		if strings.HasPrefix(strings.TrimSpace(raw), "<svg") {
			_, svg, err := cache.ParseSVGString(raw)
			return svg, err
		}
		resolved := assets.ResolvePath(baseDir, raw)
		_, svg, err := cache.LoadSVG(resolved)
		return svg, err
	}
	if v.IsObject() {
		o := v.AsObject()
		if idVal, ok := o.GetOwnDataValue(kID); ok && idVal.IsNumber() {
			if svg, ok := cache.SVG(uint64(idVal.AsNumber())); ok {
				return svg, nil
			}
		}
	}
	return nil, fmt.Errorf("invalid SVG source (expected path, inline <svg>, or loadSVG handle)")
}

func resolveSound(baseDir string, cache *assets.Cache, v engine.Value) (*render.Sound, error) {
	if v.IsString() {
		resolved := assets.ResolvePath(baseDir, v.AsString().GoString())
		_, snd, err := cache.LoadSound(resolved)
		return snd, err
	}
	if v.IsObject() {
		o := v.AsObject()
		if idVal, ok := o.GetOwnDataValue(kID); ok && idVal.IsNumber() {
			if snd, ok := cache.Sound(uint64(idVal.AsNumber())); ok {
				return snd, nil
			}
		}
	}
	return nil, fmt.Errorf("invalid sound source (expected path string or loadSound/synthSound handle)")
}

func filepathExt(p string) string {
	for i := len(p) - 1; i >= 0 && p[i] != '/' && p[i] != '\\'; i-- {
		if p[i] == '.' {
			return p[i:]
		}
	}
	return ""
}
