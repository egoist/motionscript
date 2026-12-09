package runtime

import (
	"fmt"

	"github.com/MoeForge/moejs/engine"
	"github.com/egoist/motionscript/internal/assets"
	"github.com/egoist/motionscript/internal/color"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type canvasState struct {
	p       *ui.Painter
	baseDir string
	cache   *assets.Cache
	originX float32
	originY float32
}

// buildCanvasContext creates a JS 2D drawing context object backed by *ui.Painter.
// Coordinates passed by JS are relative to the element's top-left corner (0, 0).
func buildCanvasContext(r *engine.Realm, p *ui.Painter, box ui.Rect, baseDir string, cache *assets.Cache) engine.Value {
	st := &canvasState{
		p:       p,
		baseDir: baseDir,
		cache:   cache,
		originX: box.X,
		originY: box.Y,
	}

	ctx := r.NewObject()
	ctx.SetInternal(st)
	ctx.DefineOwnDataFast(r, kWidth, engine.NumberValue(float64(box.W)), propWEC)
	ctx.DefineOwnDataFast(r, kHeight, engine.NumberValue(float64(box.H)), propWEC)

	addFn := func(name string, length int, fn engine.NativeFunc) {
		f := r.NewNativeFunction(r.InternGoString(name), length, fn)
		ctx.DefineOwnDataFast(r, engine.InternKey(name), engine.ObjectValue(f), propWEC)
	}

	// fillRect(x, y, w, h, colorOrGradient, radius?)
	addFn("fillRect", 5, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		x, _ := argFloat(r, args, 0, 0)
		y, _ := argFloat(r, args, 1, 0)
		w, _ := argFloat(r, args, 2, 0)
		h, _ := argFloat(r, args, 3, 0)
		rad, _ := argFloat(r, args, 5, 0)
		rect := ui.Rect{X: st.originX + float32(x), Y: st.originY + float32(y), W: float32(w), H: float32(h)}
		paintVal := argAt(args, 4)
		if g, ok := extractGradient(paintVal); ok {
			switch gg := g.(type) {
			case ui.LinearGradient:
				st.p.FillGradient(rect, gg, float32(rad))
			case ui.RadialGradient:
				st.p.FillRadialGradient(rect, gg, float32(rad))
			case ui.ConicGradient:
				st.p.FillConicGradient(rect, gg, float32(rad))
			}
			return engine.Undefined(), nil
		}
		c, err := parseColorVal(paintVal)
		if err != nil {
			return engine.Undefined(), r.TypeError("ctx.fillRect: %s", err.Error())
		}
		st.p.Fill(rect, c, float32(rad))
		return engine.Undefined(), nil
	})

	// strokeRect(x, y, w, h, color, lineWidth?, radius?)
	addFn("strokeRect", 5, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		x, _ := argFloat(r, args, 0, 0)
		y, _ := argFloat(r, args, 1, 0)
		w, _ := argFloat(r, args, 2, 0)
		h, _ := argFloat(r, args, 3, 0)
		c, err := parseColorVal(argAt(args, 4))
		if err != nil {
			return engine.Undefined(), r.TypeError("ctx.strokeRect: %s", err.Error())
		}
		lw, _ := argFloat(r, args, 5, 1)
		rad, _ := argFloat(r, args, 6, 0)
		rect := ui.Rect{X: st.originX + float32(x), Y: st.originY + float32(y), W: float32(w), H: float32(h)}
		st.p.Border(rect, c, float32(lw), float32(rad))
		return engine.Undefined(), nil
	})

	// line(x0, y0, x1, y1, color, lineWidth?)
	addFn("line", 5, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		x0, _ := argFloat(r, args, 0, 0)
		y0, _ := argFloat(r, args, 1, 0)
		x1, _ := argFloat(r, args, 2, 0)
		y1, _ := argFloat(r, args, 3, 0)
		c, err := parseColorVal(argAt(args, 4))
		if err != nil {
			return engine.Undefined(), r.TypeError("ctx.line: %s", err.Error())
		}
		lw, _ := argFloat(r, args, 5, 1)
		st.p.Line(st.originX+float32(x0), st.originY+float32(y0), st.originX+float32(x1), st.originY+float32(y1), float32(lw), c)
		return engine.Undefined(), nil
	})

	// circle(cx, cy, radius, fillColorOrGrad?, strokeColor?, strokeWidth?)
	addFn("circle", 4, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		cx, _ := argFloat(r, args, 0, 0)
		cy, _ := argFloat(r, args, 1, 0)
		rad, _ := argFloat(r, args, 2, 0)
		if rad <= 0 {
			return engine.Undefined(), nil
		}
		var path ui.Path
		path.Circle(st.originX+float32(cx), st.originY+float32(cy), float32(rad))
		fillVal := argAt(args, 3)
		if !fillVal.IsNullish() {
			if g, ok := extractGradient(fillVal); ok {
				paintPathGrad(st.p, &path, g)
			} else if c, err := parseColorVal(fillVal); err == nil {
				st.p.FillPath(&path, c)
			}
		}
		strokeVal := argAt(args, 4)
		if !strokeVal.IsNullish() {
			lw, _ := argFloat(r, args, 5, 1)
			if c, err := parseColorVal(strokeVal); err == nil {
				st.p.StrokePath(&path, float32(lw), c)
			}
		}
		return engine.Undefined(), nil
	})

	// fillPath(d, colorOrGrad, opts?)
	addFn("fillPath", 2, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		d, err := requireString(r, argAt(args, 0), "ctx.fillPath: SVG path string required")
		if err != nil {
			return engine.Undefined(), err
		}
		path, err := ui.ParsePath(d)
		if err != nil {
			return engine.Undefined(), r.TypeError("ctx.fillPath: %s", err.Error())
		}
		applyPathOpts(r, path, argAt(args, 2))
		st.p.Transform(ui.Translation(st.originX, st.originY), func() {
			paintVal := argAt(args, 1)
			if g, ok := extractGradient(paintVal); ok {
				paintPathGrad(st.p, path, g)
			} else if c, err := parseColorVal(paintVal); err == nil {
				st.p.FillPath(path, c)
			}
		})
		return engine.Undefined(), nil
	})

	// strokePath(d, colorOrGrad, lineWidth?, opts?)
	addFn("strokePath", 2, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		d, err := requireString(r, argAt(args, 0), "ctx.strokePath: SVG path string required")
		if err != nil {
			return engine.Undefined(), err
		}
		path, err := ui.ParsePath(d)
		if err != nil {
			return engine.Undefined(), r.TypeError("ctx.strokePath: %s", err.Error())
		}
		lw, _ := argFloat(r, args, 2, 2)
		applyPathOpts(r, path, argAt(args, 3))
		st.p.Transform(ui.Translation(st.originX, st.originY), func() {
			paintVal := argAt(args, 1)
			if g, ok := extractGradient(paintVal); ok {
				switch gg := g.(type) {
				case ui.LinearGradient:
					st.p.StrokePathGradient(path, float32(lw), gg)
				case ui.ConicGradient:
					st.p.StrokePathConicGradient(path, float32(lw), gg)
				}
			} else if c, err := parseColorVal(paintVal); err == nil {
				st.p.StrokePath(path, float32(lw), c)
			}
		})
		return engine.Undefined(), nil
	})

	// shadow(x, y, w, h, { radius, x, y, blur, spread, color })
	addFn("shadow", 5, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		x, _ := argFloat(r, args, 0, 0)
		y, _ := argFloat(r, args, 1, 0)
		w, _ := argFloat(r, args, 2, 0)
		h, _ := argFloat(r, args, 3, 0)
		var rad, ox, oy, blur, spread float32
		c := style.RGBA(0, 0, 0, 0.4)
		if opts := argAt(args, 4); opts.IsObject() {
			o := opts.AsObject()
			if v, ok := o.GetOwnDataValue(kRadius); ok && v.IsNumber() {
				rad = float32(v.AsNumber())
			}
			if v, ok := o.GetOwnDataValue(kX); ok && v.IsNumber() {
				ox = float32(v.AsNumber())
			}
			if v, ok := o.GetOwnDataValue(kY); ok && v.IsNumber() {
				oy = float32(v.AsNumber())
			}
			if v, ok := o.GetOwnDataValue(kBlur); ok && v.IsNumber() {
				blur = float32(v.AsNumber())
			}
			if v, ok := o.GetOwnDataValue(kSpread); ok && v.IsNumber() {
				spread = float32(v.AsNumber())
			}
			if v, ok := o.GetOwnDataValue(kColor); ok && v.IsString() {
				if parsed, err := color.Parse(v.AsString().GoString()); err == nil {
					c = parsed
				}
			}
		}
		rect := ui.Rect{X: st.originX + float32(x), Y: st.originY + float32(y), W: float32(w), H: float32(h)}
		st.p.Shadow(rect, rad, ox, oy, blur, spread, c)
		return engine.Undefined(), nil
	})

	// text(str, x, y, opts?)
	addFn("text", 3, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		txt, err := requireString(r, argAt(args, 0), "ctx.text: string required")
		if err != nil {
			return engine.Undefined(), err
		}
		x, _ := argFloat(r, args, 1, 0)
		y, _ := argFloat(r, args, 2, 0)
		var attrs []style.Attr
		attrs = append(attrs, style.FontSize(16), style.TextColor(style.RGB(255, 255, 255)))
		maxW := float32(0)
		if opts := argAt(args, 3); opts.IsObject() {
			o := opts.AsObject()
			if v, ok := o.GetOwnDataValue(kFontSize); ok && v.IsNumber() {
				attrs = append(attrs, style.FontSize(float32(v.AsNumber())))
			}
			if v, ok := o.GetOwnDataValue(kColor); ok && v.IsString() {
				if c, err := color.Parse(v.AsString().GoString()); err == nil {
					attrs = append(attrs, style.TextColor(c))
				}
			}
			if v, ok := o.GetOwnDataValue(kFont); ok && v.IsString() {
				attrs = append(attrs, style.Font(v.AsString().GoString()))
			}
			if v, ok := o.GetOwnDataValue(kFontFamily); ok && v.IsString() {
				attrs = append(attrs, style.Font(v.AsString().GoString()))
			}
			if v, ok := o.GetOwnDataValue(kFontWeight); ok {
				attrs = append(attrs, style.FontWeight(parseFontWeight(v)))
			}
			if v, ok := o.GetOwnDataValue(kItalic); ok {
				attrs = append(attrs, style.Italic(engine.ToBoolean(v)))
			}
			if v, ok := o.GetOwnDataValue(kMaxWidth); ok && v.IsNumber() {
				maxW = float32(v.AsNumber())
			}
		}
		span := ui.Span{Text: txt, Style: style.Of(attrs...)}
		st.p.RichText(st.originX+float32(x), st.originY+float32(y), maxW, span)
		return engine.Undefined(), nil
	})

	// image(src, x, y, w, h, fit?)
	addFn("image", 5, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		src, err := resolveImageSource(st.baseDir, st.cache, argAt(args, 0))
		if err != nil {
			return engine.Undefined(), r.TypeError("ctx.image: %s", err.Error())
		}
		x, _ := argFloat(r, args, 1, 0)
		y, _ := argFloat(r, args, 2, 0)
		w, _ := argFloat(r, args, 3, 0)
		h, _ := argFloat(r, args, 4, 0)
		fit := parseImageFit(argAt(args, 5))
		rect := ui.Rect{X: st.originX + float32(x), Y: st.originY + float32(y), W: float32(w), H: float32(h)}
		st.p.Image(src, rect, fit)
		return engine.Undefined(), nil
	})

	// clip(x, y, w, h, radius, fn)
	addFn("clip", 6, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		x, _ := argFloat(r, args, 0, 0)
		y, _ := argFloat(r, args, 1, 0)
		w, _ := argFloat(r, args, 2, 0)
		h, _ := argFloat(r, args, 3, 0)
		rad, _ := argFloat(r, args, 4, 0)
		fnVal := argAt(args, 5)
		if !engine.IsCallable(fnVal) {
			return engine.Undefined(), r.TypeError("ctx.clip: callback function required")
		}
		fnObj := fnVal.AsObject()
		rect := ui.Rect{X: st.originX + float32(x), Y: st.originY + float32(y), W: float32(w), H: float32(h)}
		var callErr error
		st.p.Clip(rect, float32(rad), func() {
			_, callErr = r.CallObject(fnObj, engine.Undefined(), nil)
		})
		if callErr != nil {
			return engine.Undefined(), callErr
		}
		return engine.Undefined(), nil
	})

	// transform({ x, y, rotate, scale, scaleX, scaleY, skewX, skewY }, fn)
	addFn("transform", 2, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		opts := argAt(args, 0)
		fnVal := argAt(args, 1)
		if !engine.IsCallable(fnVal) {
			return engine.Undefined(), r.TypeError("ctx.transform: callback function required")
		}
		m := ui.Identity
		if opts.IsObject() {
			o := opts.AsObject()
			tx := float32(getOptFloat(o, kX, 0))
			ty := float32(getOptFloat(o, kY, 0))
			if tx != 0 || ty != 0 {
				m = m.Then(ui.Translation(tx, ty))
			}
			if rot := float32(getOptFloat(o, kRotate, 0)); rot != 0 {
				m = m.Then(ui.Rotation(rot))
			}
			sx := float32(getOptFloat(o, kScaleX, 1))
			sy := float32(getOptFloat(o, kScaleY, 1))
			if sc, ok := o.GetOwnDataValue(kScale); ok && sc.IsNumber() {
				sx *= float32(sc.AsNumber())
				sy *= float32(sc.AsNumber())
			}
			if sx != 1 || sy != 1 {
				m = m.Then(ui.Scaling(sx, sy))
			}
			skx := float32(getOptFloat(o, kSkewX, 0))
			sky := float32(getOptFloat(o, kSkewY, 0))
			if skx != 0 || sky != 0 {
				m = m.Then(ui.Skewing(skx, sky))
			}
		}
		fnObj := fnVal.AsObject()
		var callErr error
		st.p.Transform(m, func() {
			_, callErr = r.CallObject(fnObj, engine.Undefined(), nil)
		})
		if callErr != nil {
			return engine.Undefined(), callErr
		}
		return engine.Undefined(), nil
	})

	return engine.ObjectValue(ctx)
}

func paintPathGrad(p *ui.Painter, path *ui.Path, g ui.Gradient) {
	switch gg := g.(type) {
	case ui.LinearGradient:
		p.FillPathGradient(path, gg)
	case ui.RadialGradient:
		p.FillPathRadialGradient(path, gg)
	case ui.ConicGradient:
		p.FillPathConicGradient(path, gg)
	}
}

func applyPathOpts(r *engine.Realm, path *ui.Path, v engine.Value) {
	if !v.IsObject() {
		return
	}
	o := v.AsObject()
	if capVal, ok := o.GetOwnDataValue(kStrokeCap); ok && capVal.IsString() {
		switch capVal.AsString().GoString() {
		case "round":
			path.Cap(ui.RoundCap)
		case "square":
			path.Cap(ui.SquareCap)
		default:
			path.Cap(ui.ButtCap)
		}
	}
	if joinVal, ok := o.GetOwnDataValue(kStrokeJoin); ok && joinVal.IsString() {
		switch joinVal.AsString().GoString() {
		case "round":
			path.Join(ui.RoundJoin)
		case "bevel":
			path.Join(ui.BevelJoin)
		default:
			path.Join(ui.MiterJoin)
		}
	}
	if ruleVal, ok := o.GetOwnDataValue(kFillRule); ok && ruleVal.IsString() {
		if ruleVal.AsString().GoString() == "evenodd" {
			path.FillRule(ui.EvenOdd)
		} else {
			path.FillRule(ui.NonZero)
		}
	}
	if dashVal, ok := o.GetOwnDataValue(kDash); ok && engine.IsArray(dashVal) {
		if fs, err := extractFloatSlice(r, dashVal); err == nil && len(fs) > 0 {
			off := float32(getOptFloat(o, kDashOffset, 0))
			ds := make([]float32, len(fs))
			for i, x := range fs {
				ds[i] = float32(x)
			}
			path.Dash(off, ds...)
		}
	}
	if trimVal, ok := o.GetOwnDataValue(kTrim); ok {
		if trimVal.IsNumber() {
			path.Trim(0, float32(trimVal.AsNumber()))
		} else if engine.IsArray(trimVal) {
			if fs, err := extractFloatSlice(r, trimVal); err == nil && len(fs) >= 2 {
				path.Trim(float32(fs[0]), float32(fs[1]))
			}
		}
	}
}

func getOptFloat(o *engine.Object, key engine.PropertyKey, def float64) float64 {
	if v, ok := o.GetOwnDataValue(key); ok && v.IsNumber() {
		return v.AsNumber()
	}
	return def
}

func parseColorVal(v engine.Value) (style.Color, error) {
	if !v.IsString() {
		return style.Color{}, fmt.Errorf("color must be a string")
	}
	return color.Parse(v.AsString().GoString())
}
