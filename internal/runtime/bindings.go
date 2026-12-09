package runtime

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"time"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/engine"
	"github.com/egoist/motionscript/internal/assets"
	"github.com/egoist/motionscript/internal/color"
	"github.com/egoist/mygo/plugins/render"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const propWEC = 7 // Writable | Enumerable | Configurable

// realmState holds per-moejs.Runtime object templates and shared prototypes
// so per-frame VNode and Frame allocations stay monomorphic (1 allocation each,
// zero per-frame method/closure allocations).
type realmState struct {
	vnodeTmpl  *engine.ObjectTemplate
	frameProto *engine.Object
	frameTmpl  *engine.ObjectTemplate
	baseDir    string
	assets     *assets.Cache
}

type easingHandle struct {
	fn ui.Easing
}

type gradientHandle struct {
	grad ui.Gradient
}

type frameHandle struct {
	st     *realmState
	f      render.Frame
	width  float64
	height float64
	scale  float64
	pixelW int
	pixelH int
}

var framePropKeys = []engine.PropertyKey{
	kIndex,
	kExact,
	kTime,
	kSeconds,
	kProgress,
	kCount,
	kFPS,
	kWidth,
	kHeight,
	kPixelWidth,
	kPixelHeight,
	kScale,
	kShows,
}

func newRealmState(r *engine.Realm, baseDir string, cache *assets.Cache) *realmState {
	st := &realmState{
		vnodeTmpl: r.NewObjectTemplate(
			r.ObjectPrototype,
			[]engine.PropertyKey{kKind, kProps, kChildren},
			propWEC,
		),
		baseDir: baseDir,
		assets:  cache,
	}

	// Build shared Frame.prototype ONCE per runtime so creating a Frame object
	// allocates zero method objects and zero closures.
	proto := r.NewObject()
	proto.DefineOwnDataFast(r, engine.InternKey("interpolate"), engine.ObjectValue(
		r.NewNativeFunction(r.InternGoString("interpolate"), 2, frameMethodInterpolate),
	), propWEC)
	proto.DefineOwnDataFast(r, engine.InternKey("interpolateColor"), engine.ObjectValue(
		r.NewNativeFunction(r.InternGoString("interpolateColor"), 2, frameMethodInterpolateColor),
	), propWEC)
	proto.DefineOwnDataFast(r, engine.InternKey("spring"), engine.ObjectValue(
		r.NewNativeFunction(r.InternGoString("spring"), 0, frameMethodSpring),
	), propWEC)
	proto.DefineOwnDataFast(r, engine.InternKey("springIn"), engine.ObjectValue(
		r.NewNativeFunction(r.InternGoString("springIn"), 1, frameMethodSpringIn),
	), propWEC)
	proto.DefineOwnDataFast(r, engine.InternKey("shift"), engine.ObjectValue(
		r.NewNativeFunction(r.InternGoString("shift"), 1, frameMethodShift),
	), propWEC)
	proto.DefineOwnDataFast(r, engine.InternKey("loop"), engine.ObjectValue(
		r.NewNativeFunction(r.InternGoString("loop"), 1, frameMethodLoop),
	), propWEC)
	proto.DefineOwnDataFast(r, engine.InternKey("frames"), engine.ObjectValue(
		r.NewNativeFunction(r.InternGoString("frames"), 1, frameMethodFrames),
	), propWEC)

	st.frameProto = proto
	st.frameTmpl = r.NewObjectTemplate(proto, framePropKeys, propWEC)
	return st
}

// Package-level Frame.prototype method implementations (zero closure allocations).
func frameMethodInterpolate(r *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	fh, ok := thisFrameHandle(this)
	if !ok {
		return engine.Undefined(), r.TypeError("incompatible Frame receiver")
	}
	var inBuf, outBuf [8]float64
	inRange, err := extractFloatSliceInto(r, argAt(args, 0), inBuf[:0])
	if err != nil {
		return engine.Undefined(), r.TypeError("frame.interpolate: inputRange must be an array of numbers")
	}
	outRange, err := extractFloatSliceInto(r, argAt(args, 1), outBuf[:0])
	if err != nil {
		return engine.Undefined(), r.TypeError("frame.interpolate: outputRange must be an array of numbers")
	}
	if len(inRange) < 2 || len(inRange) != len(outRange) {
		return engine.Undefined(), r.RangeError("frame.interpolate: ranges must have equal length >= 2")
	}
	opt, err := parseInterpolationOpts(r, argAt(args, 2))
	if err != nil {
		return engine.Undefined(), err
	}
	return engine.NumberValue(fh.f.Interpolate(inRange, outRange, opt)), nil
}

func frameMethodInterpolateColor(r *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	fh, ok := thisFrameHandle(this)
	if !ok {
		return engine.Undefined(), r.TypeError("incompatible Frame receiver")
	}
	var inBuf [8]float64
	inRange, err := extractFloatSliceInto(r, argAt(args, 0), inBuf[:0])
	if err != nil {
		return engine.Undefined(), r.TypeError("frame.interpolateColor: inputRange must be an array of numbers")
	}
	colors, err := extractColorSlice(r, argAt(args, 1))
	if err != nil {
		return engine.Undefined(), r.TypeError("frame.interpolateColor: %s", err.Error())
	}
	if len(inRange) < 2 || len(inRange) != len(colors) {
		return engine.Undefined(), r.RangeError("frame.interpolateColor: ranges must have equal length >= 2")
	}
	opt, err := parseInterpolationOpts(r, argAt(args, 2))
	if err != nil {
		return engine.Undefined(), err
	}
	c := render.InterpolateColor(fh.f.Exact(), inRange, colors, opt)
	return engine.StringValue(r.InternGoString(color.FormatHex(c))), nil
}

func frameMethodSpring(r *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	fh, ok := thisFrameHandle(this)
	if !ok {
		return engine.Undefined(), r.TypeError("incompatible Frame receiver")
	}
	sp, delayFrames, fps := parseSpringOptions(r, argAt(args, 0), this)
	tSec := fh.f.Seconds() - delayFrames/fps
	if tSec <= 0 {
		return engine.NumberValue(0), nil
	}
	return engine.NumberValue(sp.Progress(time.Duration(tSec * float64(time.Second)))), nil
}

func frameMethodSpringIn(r *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	fh, ok := thisFrameHandle(this)
	if !ok {
		return engine.Undefined(), r.TypeError("incompatible Frame receiver")
	}
	nFrames, err := argFloat(r, args, 0, 30)
	if err != nil {
		return engine.Undefined(), err
	}
	sp, delayFrames, fps := parseSpringOptions(r, argAt(args, 1), this)
	if delayFrames != 0 {
		tSec := fh.f.Seconds() - delayFrames/fps
		if tSec <= 0 || nFrames <= 0 {
			return engine.NumberValue(0), nil
		}
		settle := sp.SettleTime()
		target := time.Duration(nFrames / fps * float64(time.Second))
		if settle <= 0 || target <= 0 {
			return engine.NumberValue(1), nil
		}
		return engine.NumberValue(sp.Progress(time.Duration(tSec * float64(time.Second) * float64(settle) / float64(target)))), nil
	}
	return engine.NumberValue(fh.f.SpringIn(sp, int(math.Round(nFrames)))), nil
}

func frameMethodShift(r *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	fh, ok := thisFrameHandle(this)
	if !ok {
		return engine.Undefined(), r.TypeError("incompatible Frame receiver")
	}
	from, _ := argFloat(r, args, 0, 0)
	count := 0
	if len(args) >= 2 && args[1].IsNumber() {
		count = int(math.Round(args[1].AsNumber()))
	}
	shifted := fh.f.Shift(int(math.Round(from)), count)
	return buildFrameObject(fh.st, r, shifted, fh.pixelW, fh.pixelH, float32(fh.scale)), nil
}

func frameMethodLoop(r *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	fh, ok := thisFrameHandle(this)
	if !ok {
		return engine.Undefined(), r.TypeError("incompatible Frame receiver")
	}
	n, _ := argFloat(r, args, 0, 0)
	cnt := int(math.Round(n))
	if cnt <= 0 {
		return engine.Undefined(), r.RangeError("frame.loop: count must be > 0")
	}
	looped := fh.f.Loop(cnt)
	return buildFrameObject(fh.st, r, looped, fh.pixelW, fh.pixelH, float32(fh.scale)), nil
}

func frameMethodFrames(r *engine.Realm, this engine.Value, args []engine.Value) (engine.Value, error) {
	fh, ok := thisFrameHandle(this)
	if !ok {
		return engine.Undefined(), r.TypeError("incompatible Frame receiver")
	}
	secs, _ := argFloat(r, args, 0, 0)
	return engine.IntValue(fh.f.Frames(time.Duration(secs * float64(time.Second)))), nil
}

// installConsole installs console.log/info/warn/error on globalThis.
func installConsole(rt *moejs.Runtime, out io.Writer) {
	if out == nil {
		out = os.Stderr
	}
	r := rt.Realm()
	consoleObj := r.NewObject()
	makeLog := func(prefix string) *engine.Object {
		return r.NewNativeFunction(r.InternGoString(prefix), 0, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
			parts := make([]string, len(args))
			for i, a := range args {
				parts[i] = formatConsoleValue(r, a)
			}
			if prefix == "warn" || prefix == "error" {
				fmt.Fprintf(out, "[%s] %s\n", prefix, strings.Join(parts, " "))
			} else {
				fmt.Fprintln(out, strings.Join(parts, " "))
			}
			return engine.Undefined(), nil
		})
	}
	consoleObj.DefineOwnDataFast(r, engine.InternKey("log"), engine.ObjectValue(makeLog("log")), propWEC)
	consoleObj.DefineOwnDataFast(r, engine.InternKey("info"), engine.ObjectValue(makeLog("info")), propWEC)
	consoleObj.DefineOwnDataFast(r, engine.InternKey("warn"), engine.ObjectValue(makeLog("warn")), propWEC)
	consoleObj.DefineOwnDataFast(r, engine.InternKey("error"), engine.ObjectValue(makeLog("error")), propWEC)
	_ = rt.SetGlobal("console", engine.ObjectValue(consoleObj))
}

func formatConsoleValue(r *engine.Realm, v engine.Value) string {
	switch v.Type() {
	case engine.TypeUndefined:
		return "undefined"
	case engine.TypeNull:
		return "null"
	case engine.TypeBoolean:
		if v.AsBool() {
			return "true"
		}
		return "false"
	case engine.TypeNumber:
		return fmt.Sprintf("%g", v.AsNumber())
	case engine.TypeString:
		return v.AsString().GoString()
	default:
		if s, err := r.ToString(v); err == nil {
			return s.GoString()
		}
		return "[Object]"
	}
}

// buildMotionScriptBinding constructs the "motionscript" module binding object for one Runtime.
func buildMotionScriptBinding(r *engine.Realm, baseDir string, cache *assets.Cache) *engine.Object {
	st := newRealmState(r, baseDir, cache)

	b := r.NewObject()
	b.KeepShape()
	b.SetInternal(st)

	setFn := func(name string, length int, fn engine.NativeFunc) {
		f := r.NewNativeFunction(r.InternGoString(name), length, fn)
		b.DefineOwnDataFast(r, engine.InternKey(name), engine.ObjectValue(f), propWEC)
	}

	// defineVideo(config) -> config
	setFn("defineVideo", 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		if len(args) == 0 || !args[0].IsObject() {
			return engine.Undefined(), r.TypeError("defineVideo expects a configuration object")
		}
		return args[0], nil
	})

	// Helper to create a VNode quickly using the monomorphic template (stack array avoids slice heap alloc).
	makeVNode := func(r *engine.Realm, kind nodeKind, props, children engine.Value) engine.Value {
		if props.IsNullish() {
			props = engine.Null()
		}
		if children.IsNullish() {
			children = engine.Undefined()
		}
		vals := [3]engine.Value{
			engine.IntValue(int(kind)),
			props,
			children,
		}
		obj := r.NewObjectFrom(st.vnodeTmpl, vals[:])
		return engine.ObjectValue(obj)
	}

	// Register all built-in component constructors (work as both JSX tags and plain JS calls!)
	registerComp := func(name string, kind nodeKind) *engine.Object {
		fn := r.NewNativeDataFunction(r.InternGoString(name), 1, func(r *engine.Realm, fd *engine.FunctionData, _ engine.Value, args []engine.Value) (engine.Value, error) {
			k := fd.Data().(nodeKind)
			if len(args) == 0 {
				return makeVNode(r, k, engine.Null(), engine.Undefined()), nil
			}
			first := args[0]
			if !isPlainPropsObject(first) {
				if len(args) == 1 {
					return makeVNode(r, k, engine.Null(), first), nil
				}
				arr := r.NewArray(args...)
				return makeVNode(r, k, engine.Null(), engine.ObjectValue(arr)), nil
			}
			propsObj := first.AsObject()
			children := engine.Undefined()
			if len(args) == 1 {
				if c, ok := propsObj.GetOwnDataValue(kChildren); ok {
					children = c
				}
			} else if len(args) == 2 {
				children = args[1]
			} else {
				arr := r.NewArray(args[1:]...)
				children = engine.ObjectValue(arr)
			}
			return makeVNode(r, k, first, children), nil
		}, kind)
		b.DefineOwnDataFast(r, engine.InternKey(name), engine.ObjectValue(fn), propWEC)
		return fn
	}

	registerComp("Fragment", nodeFragment)
	registerComp("Box", nodeBox)
	registerComp("Column", nodeColumn)
	registerComp("Row", nodeRow)
	registerComp("Stack", nodeStack)
	registerComp("Layer", nodeLayer)
	registerComp("Grid", nodeGrid)
	registerComp("Spacer", nodeSpacer)
	registerComp("Divider", nodeDivider)
	registerComp("Text", nodeText)
	registerComp("RichText", nodeRichText)
	registerComp("Image", nodeImage)
	registerComp("SVG", nodeSVG)
	registerComp("Icon", nodeIcon)
	registerComp("Path", nodePath)
	registerComp("Canvas", nodeCanvas)
	registerComp("Code", nodeCode)
	registerComp("Markdown", nodeMarkdown)
	registerComp("Shader", nodeShader)
	registerComp("Sequence", nodeSequence)
	registerComp("Audio", nodeAudio)
	registerComp("Button", nodeButton)
	registerComp("PrimaryButton", nodePrimaryButton)
	registerComp("Badge", nodeBadge)
	registerComp("Switch", nodeSwitch)
	registerComp("Slider", nodeSlider)
	registerComp("ProgressBar", nodeProgressBar)
	registerComp("Spinner", nodeSpinner)

	// jsx(type, props) — fast path for built-in components, calls user components directly.
	setFn("jsx", 2, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		if len(args) == 0 {
			return engine.Null(), nil
		}
		typ := args[0]
		var props engine.Value = engine.Null()
		if len(args) >= 2 && !args[1].IsNullish() {
			props = args[1]
		}

		if typ.IsObject() {
			obj := typ.AsObject()
			if fd := obj.FunctionData(); fd != nil {
				if k, ok := fd.Data().(nodeKind); ok {
					children := engine.Undefined()
					if props.IsObject() {
						if c, ok := props.AsObject().GetOwnDataValue(kChildren); ok {
							children = c
						}
					}
					return makeVNode(r, k, props, children), nil
				}
			}
			if obj.IsCallable() {
				arg := props
				if arg.IsNullish() {
					arg = engine.ObjectValue(r.NewObject())
				}
				callArgs := [1]engine.Value{arg}
				return r.CallObject(obj, engine.Undefined(), callArgs[:])
			}
		}

		if typ.IsString() {
			tag := strings.ToLower(typ.AsString().GoString())
			if k, ok := nodeKindByTag[tag]; ok {
				children := engine.Undefined()
				if props.IsObject() {
					if c, ok := props.AsObject().GetOwnDataValue(kChildren); ok {
						children = c
					}
				}
				return makeVNode(r, k, props, children), nil
			}
			return engine.Undefined(), r.TypeError("unknown motionscript element <%s>", typ.AsString().GoString())
		}

		return engine.Undefined(), r.TypeError("invalid JSX element type")
	})

	// Math & Animation helpers
	setFn("clamp", 3, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		v, err := argFloat(r, args, 0, 0)
		if err != nil {
			return engine.Undefined(), err
		}
		lo, err := argFloat(r, args, 1, 0)
		if err != nil {
			return engine.Undefined(), err
		}
		hi, err := argFloat(r, args, 2, 1)
		if err != nil {
			return engine.Undefined(), err
		}
		return engine.NumberValue(max(lo, min(hi, v))), nil
	})

	setFn("lerp", 3, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		a, err := argFloat(r, args, 0, 0)
		if err != nil {
			return engine.Undefined(), err
		}
		bVal, err := argFloat(r, args, 1, 1)
		if err != nil {
			return engine.Undefined(), err
		}
		t, err := argFloat(r, args, 2, 0)
		if err != nil {
			return engine.Undefined(), err
		}
		return engine.NumberValue(a + (bVal-a)*t), nil
	})

	setFn("remap", 5, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		v, err := argFloat(r, args, 0, 0)
		if err != nil {
			return engine.Undefined(), err
		}
		inMin, _ := argFloat(r, args, 1, 0)
		inMax, _ := argFloat(r, args, 2, 1)
		outMin, _ := argFloat(r, args, 3, 0)
		outMax, _ := argFloat(r, args, 4, 1)
		if inMax == inMin {
			return engine.NumberValue(outMin), nil
		}
		t := (v - inMin) / (inMax - inMin)
		return engine.NumberValue(outMin + (outMax-outMin)*t), nil
	})

	// Easing functions namespace
	easeObj := buildEaseObject(r)
	b.DefineOwnDataFast(r, engine.InternKey("ease"), engine.ObjectValue(easeObj), propWEC)

	// interpolate(value, inputRange, outputRange, opts?) — stack-buffered for zero heap allocs
	setFn("interpolate", 3, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		x, err := argFloat(r, args, 0, 0)
		if err != nil {
			return engine.Undefined(), err
		}
		var inBuf, outBuf [8]float64
		inRange, err := extractFloatSliceInto(r, argAt(args, 1), inBuf[:0])
		if err != nil {
			return engine.Undefined(), r.TypeError("interpolate: inputRange must be an array of numbers")
		}
		outRange, err := extractFloatSliceInto(r, argAt(args, 2), outBuf[:0])
		if err != nil {
			return engine.Undefined(), r.TypeError("interpolate: outputRange must be an array of numbers")
		}
		if len(inRange) < 2 || len(inRange) != len(outRange) {
			return engine.Undefined(), r.RangeError("interpolate: inputRange and outputRange must have equal length >= 2")
		}
		opt, err := parseInterpolationOpts(r, argAt(args, 3))
		if err != nil {
			return engine.Undefined(), err
		}
		return engine.NumberValue(render.Interpolate(x, inRange, outRange, opt)), nil
	})

	// interpolateColor(value, inputRange, colors, opts?)
	setFn("interpolateColor", 3, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		x, err := argFloat(r, args, 0, 0)
		if err != nil {
			return engine.Undefined(), err
		}
		var inBuf [8]float64
		inRange, err := extractFloatSliceInto(r, argAt(args, 1), inBuf[:0])
		if err != nil {
			return engine.Undefined(), r.TypeError("interpolateColor: inputRange must be an array of numbers")
		}
		colors, err := extractColorSlice(r, argAt(args, 2))
		if err != nil {
			return engine.Undefined(), r.TypeError("interpolateColor: %s", err.Error())
		}
		if len(inRange) < 2 || len(inRange) != len(colors) {
			return engine.Undefined(), r.RangeError("interpolateColor: inputRange and colors must have equal length >= 2")
		}
		opt, err := parseInterpolationOpts(r, argAt(args, 3))
		if err != nil {
			return engine.Undefined(), err
		}
		c := render.InterpolateColor(x, inRange, colors, opt)
		return engine.StringValue(r.InternGoString(color.FormatHex(c))), nil
	})

	// spring(frameOrNumber, opts?)
	setFn("spring", 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		tSec, err := extractTimeForSpring(r, argAt(args, 0), argAt(args, 1))
		if err != nil {
			return engine.Undefined(), err
		}
		sp, delayFrames, fps := parseSpringOptions(r, argAt(args, 1), argAt(args, 0))
		tSec -= delayFrames / fps
		if tSec <= 0 {
			return engine.NumberValue(0), nil
		}
		return engine.NumberValue(sp.Progress(time.Duration(tSec * float64(time.Second)))), nil
	})

	// springIn(frame, frames, opts?)
	setFn("springIn", 2, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		framesVal, err := argFloat(r, args, 1, 30)
		if err != nil {
			return engine.Undefined(), err
		}
		sp, delayFrames, fps := parseSpringOptions(r, argAt(args, 2), argAt(args, 0))
		tSec, err := extractTimeForSpring(r, argAt(args, 0), argAt(args, 2))
		if err != nil {
			return engine.Undefined(), err
		}
		tSec -= delayFrames / fps
		if tSec <= 0 || framesVal <= 0 {
			return engine.NumberValue(0), nil
		}
		settle := sp.SettleTime()
		target := time.Duration(framesVal / fps * float64(time.Second))
		if settle <= 0 || target <= 0 {
			return engine.NumberValue(1), nil
		}
		scaled := time.Duration(tSec * float64(time.Second) * float64(settle) / float64(target))
		return engine.NumberValue(sp.Progress(scaled)), nil
	})

	// Gradients
	setFn("linearGradient", 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		g, err := parseLinearGradient(r, argAt(args, 0))
		if err != nil {
			return engine.Undefined(), r.TypeError("%s", err.Error())
		}
		obj := r.NewObject()
		obj.SetInternal(gradientHandle{grad: g})
		return engine.ObjectValue(obj), nil
	})
	setFn("radialGradient", 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		g, err := parseRadialGradient(r, argAt(args, 0))
		if err != nil {
			return engine.Undefined(), r.TypeError("%s", err.Error())
		}
		obj := r.NewObject()
		obj.SetInternal(gradientHandle{grad: g})
		return engine.ObjectValue(obj), nil
	})
	setFn("conicGradient", 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		g, err := parseConicGradient(r, argAt(args, 0))
		if err != nil {
			return engine.Undefined(), r.TypeError("%s", err.Error())
		}
		obj := r.NewObject()
		obj.SetInternal(gradientHandle{grad: g})
		return engine.ObjectValue(obj), nil
	})
	setFn("stripes", 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		g, err := parseStripes(r, argAt(args, 0))
		if err != nil {
			return engine.Undefined(), r.TypeError("%s", err.Error())
		}
		obj := r.NewObject()
		obj.SetInternal(gradientHandle{grad: g})
		return engine.ObjectValue(obj), nil
	})

	// Asset loaders
	setFn("loadImage", 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		pStr, err := requireString(r, argAt(args, 0), "loadImage: path must be a string")
		if err != nil {
			return engine.Undefined(), err
		}
		resolved := assets.ResolvePath(baseDir, pStr)
		id, bmp, err := cache.LoadBitmap(resolved)
		if err != nil {
			return engine.Undefined(), err
		}
		w, h := bmp.Size()
		obj := r.NewObject()
		obj.DefineOwnDataFast(r, kAsset, engine.StringValue(r.InternGoString("image")), propWEC)
		obj.DefineOwnDataFast(r, kID, engine.NumberValue(float64(id)), propWEC)
		obj.DefineOwnDataFast(r, kWidth, engine.IntValue(w), propWEC)
		obj.DefineOwnDataFast(r, kHeight, engine.IntValue(h), propWEC)
		obj.DefineOwnDataFast(r, kPath, engine.StringValue(r.InternGoString(resolved)), propWEC)
		return engine.ObjectValue(obj), nil
	})

	setFn("loadSVG", 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		pStr, err := requireString(r, argAt(args, 0), "loadSVG: path must be a string")
		if err != nil {
			return engine.Undefined(), err
		}
		resolved := assets.ResolvePath(baseDir, pStr)
		id, svg, err := cache.LoadSVG(resolved)
		if err != nil {
			return engine.Undefined(), err
		}
		w, h := svg.Size()
		obj := r.NewObject()
		obj.DefineOwnDataFast(r, kAsset, engine.StringValue(r.InternGoString("svg")), propWEC)
		obj.DefineOwnDataFast(r, kID, engine.NumberValue(float64(id)), propWEC)
		obj.DefineOwnDataFast(r, kWidth, engine.NumberValue(float64(w)), propWEC)
		obj.DefineOwnDataFast(r, kHeight, engine.NumberValue(float64(h)), propWEC)
		obj.DefineOwnDataFast(r, kPath, engine.StringValue(r.InternGoString(resolved)), propWEC)
		return engine.ObjectValue(obj), nil
	})

	setFn("parseSVG", 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		markup, err := requireString(r, argAt(args, 0), "parseSVG: markup must be a string")
		if err != nil {
			return engine.Undefined(), err
		}
		id, svg, err := cache.ParseSVGString(markup)
		if err != nil {
			return engine.Undefined(), err
		}
		w, h := svg.Size()
		obj := r.NewObject()
		obj.DefineOwnDataFast(r, kAsset, engine.StringValue(r.InternGoString("svg")), propWEC)
		obj.DefineOwnDataFast(r, kID, engine.NumberValue(float64(id)), propWEC)
		obj.DefineOwnDataFast(r, kWidth, engine.NumberValue(float64(w)), propWEC)
		obj.DefineOwnDataFast(r, kHeight, engine.NumberValue(float64(h)), propWEC)
		return engine.ObjectValue(obj), nil
	})

	setFn("loadSound", 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		pStr, err := requireString(r, argAt(args, 0), "loadSound: path must be a string")
		if err != nil {
			return engine.Undefined(), err
		}
		resolved := assets.ResolvePath(baseDir, pStr)
		id, snd, err := cache.LoadSound(resolved)
		if err != nil {
			return engine.Undefined(), err
		}
		obj := r.NewObject()
		obj.DefineOwnDataFast(r, kAsset, engine.StringValue(r.InternGoString("sound")), propWEC)
		obj.DefineOwnDataFast(r, kID, engine.NumberValue(float64(id)), propWEC)
		obj.DefineOwnDataFast(r, kDuration, engine.NumberValue(snd.Duration().Seconds()), propWEC)
		obj.DefineOwnDataFast(r, kPath, engine.StringValue(r.InternGoString(resolved)), propWEC)
		return engine.ObjectValue(obj), nil
	})

	setFn("loadFont", 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		pStr, err := requireString(r, argAt(args, 0), "loadFont: path must be a string")
		if err != nil {
			return engine.Undefined(), err
		}
		family := ""
		if len(args) >= 2 && args[1].IsString() {
			family = args[1].AsString().GoString()
		}
		resolved := assets.ResolvePath(baseDir, pStr)
		if err := cache.LoadFont(resolved, family); err != nil {
			return engine.Undefined(), err
		}
		return engine.Undefined(), nil
	})

	// createSound({ sampleRate?, channels?, samples })
	setFn("createSound", 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		if len(args) == 0 || !args[0].IsObject() {
			return engine.Undefined(), r.TypeError("createSound expects an options object")
		}
		optsObj := args[0].AsObject()
		rate := 48000
		if v, ok := optsObj.GetOwnDataValue(kSampleRate); ok && v.IsNumber() {
			rate = int(v.AsNumber())
		}
		channels := 1
		if v, ok := optsObj.GetOwnDataValue(kChannels); ok && v.IsNumber() {
			channels = int(v.AsNumber())
		}
		if rate <= 0 || (channels != 1 && channels != 2) {
			return engine.Undefined(), r.RangeError("createSound: sampleRate must be > 0 and channels must be 1 or 2")
		}
		samplesVal, ok := optsObj.GetOwnDataValue(kSamples)
		if !ok || !samplesVal.IsObject() {
			return engine.Undefined(), r.TypeError("createSound: samples must be a Float32Array or number[]")
		}
		pcm, err := extractFloat32Samples(r, samplesVal)
		if err != nil {
			return engine.Undefined(), err
		}
		snd := render.SoundOf(rate, channels, pcm)
		id := cache.RegisterSound(snd)
		obj := r.NewObject()
		obj.DefineOwnDataFast(r, kAsset, engine.StringValue(r.InternGoString("sound")), propWEC)
		obj.DefineOwnDataFast(r, kID, engine.NumberValue(float64(id)), propWEC)
		obj.DefineOwnDataFast(r, kDuration, engine.NumberValue(snd.Duration().Seconds()), propWEC)
		return engine.ObjectValue(obj), nil
	})

	// synthSound(durationSeconds, fn(t, i) => sample, sampleRate?)
	setFn("synthSound", 2, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		dur, err := argFloat(r, args, 0, 0)
		if err != nil || dur <= 0 {
			return engine.Undefined(), r.RangeError("synthSound: duration must be > 0 seconds")
		}
		fnVal := argAt(args, 1)
		if !engine.IsCallable(fnVal) {
			return engine.Undefined(), r.TypeError("synthSound: second argument must be a function (t, i) => number")
		}
		rate := 48000
		if len(args) >= 3 && args[2].IsNumber() {
			rate = int(args[2].AsNumber())
		}
		if rate <= 0 {
			return engine.Undefined(), r.RangeError("synthSound: sampleRate must be > 0")
		}
		n := int(math.Round(dur * float64(rate)))
		pcm := make([]float32, n)
		fnObj := fnVal.AsObject()
		var callArgs [2]engine.Value
		invRate := 1.0 / float64(rate)
		for i := range n {
			callArgs[0] = engine.NumberValue(float64(i) * invRate)
			callArgs[1] = engine.IntValue(i)
			v, err := r.CallObject(fnObj, engine.Undefined(), callArgs[:])
			if err != nil {
				return engine.Undefined(), err
			}
			if v.IsNumber() {
				pcm[i] = float32(v.AsNumber())
			}
		}
		snd := render.SoundOf(rate, 1, pcm)
		id := cache.RegisterSound(snd)
		obj := r.NewObject()
		obj.DefineOwnDataFast(r, kAsset, engine.StringValue(r.InternGoString("sound")), propWEC)
		obj.DefineOwnDataFast(r, kID, engine.NumberValue(float64(id)), propWEC)
		obj.DefineOwnDataFast(r, kDuration, engine.NumberValue(snd.Duration().Seconds()), propWEC)
		return engine.ObjectValue(obj), nil
	})

	setFn("readText", 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		pStr, err := requireString(r, argAt(args, 0), "readText: path must be a string")
		if err != nil {
			return engine.Undefined(), err
		}
		resolved := assets.ResolvePath(baseDir, pStr)
		data, err := os.ReadFile(resolved)
		if err != nil {
			return engine.Undefined(), err
		}
		cache.TrackFile(resolved)
		return engine.StringValue(engine.FromGoString(string(data))), nil
	})

	setFn("readJSON", 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		pStr, err := requireString(r, argAt(args, 0), "readJSON: path must be a string")
		if err != nil {
			return engine.Undefined(), err
		}
		resolved := assets.ResolvePath(baseDir, pStr)
		data, err := os.ReadFile(resolved)
		if err != nil {
			return engine.Undefined(), err
		}
		cache.TrackFile(resolved)
		var parsed any
		if err := json.Unmarshal(data, &parsed); err != nil {
			return engine.Undefined(), fmt.Errorf("readJSON %q: %w", pStr, err)
		}
		return goValueToJS(r, parsed), nil
	})

	return b
}

func buildEaseObject(r *engine.Realm) *engine.Object {
	easeObj := r.NewObject()
	makeEaseFn := func(name string, fn ui.Easing) *engine.Object {
		o := r.NewNativeDataFunction(r.InternGoString(name), 1, func(r *engine.Realm, fd *engine.FunctionData, _ engine.Value, args []engine.Value) (engine.Value, error) {
			e := fd.Data().(easingHandle).fn
			t, err := argFloat(r, args, 0, 0)
			if err != nil {
				return engine.Undefined(), err
			}
			return engine.NumberValue(float64(e(float32(t)))), nil
		}, easingHandle{fn: fn})
		return o
	}
	easeObj.DefineOwnDataFast(r, engine.InternKey("linear"), engine.ObjectValue(makeEaseFn("linear", ui.Linear)), propWEC)
	easeObj.DefineOwnDataFast(r, engine.InternKey("in"), engine.ObjectValue(makeEaseFn("in", ui.EaseIn)), propWEC)
	easeObj.DefineOwnDataFast(r, engine.InternKey("out"), engine.ObjectValue(makeEaseFn("out", ui.EaseOut)), propWEC)
	easeObj.DefineOwnDataFast(r, engine.InternKey("inOut"), engine.ObjectValue(makeEaseFn("inOut", ui.EaseInOut)), propWEC)

	cb := r.NewNativeFunction(r.InternGoString("cubicBezier"), 4, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		x1, _ := argFloat(r, args, 0, 0)
		y1, _ := argFloat(r, args, 1, 0)
		x2, _ := argFloat(r, args, 2, 1)
		y2, _ := argFloat(r, args, 3, 1)
		fn := ui.CubicBezier(float32(x1), float32(y1), float32(x2), float32(y2))
		return engine.ObjectValue(makeEaseFn("cubicBezier", fn)), nil
	})
	easeObj.DefineOwnDataFast(r, engine.InternKey("cubicBezier"), engine.ObjectValue(cb), propWEC)

	bounce := r.NewNativeFunction(r.InternGoString("bounce"), 1, func(r *engine.Realm, _ engine.Value, args []engine.Value) (engine.Value, error) {
		inner := ui.EaseInOut
		if len(args) > 0 && !args[0].IsNullish() {
			if e, ok := extractEasing(r, args[0]); ok {
				inner = e
			}
		}
		fn := ui.Bounce(inner)
		return engine.ObjectValue(makeEaseFn("bounce", fn)), nil
	})
	easeObj.DefineOwnDataFast(r, engine.InternKey("bounce"), engine.ObjectValue(bounce), propWEC)

	return easeObj
}

// buildFrameObject creates a monomorphic Frame JS object in 1 allocation using
// the runtime's precomputed frameTmpl + shared Frame.prototype (zero method allocations).
func buildFrameObject(st *realmState, r *engine.Realm, f render.Frame, pixelW, pixelH int, scale float32) engine.Value {
	sc := float64(scale)
	if sc <= 0 {
		sc = 1
	}
	w := float64(pixelW) / sc
	h := float64(pixelH) / sc
	exact := f.Exact()
	secs := f.Seconds()

	vals := [13]engine.Value{
		engine.IntValue(f.Index()),
		engine.NumberValue(exact),
		engine.NumberValue(secs * 1000),
		engine.NumberValue(secs),
		engine.NumberValue(f.Progress()),
		engine.IntValue(f.Count),
		engine.NumberValue(f.FPS),
		engine.NumberValue(w),
		engine.NumberValue(h),
		engine.IntValue(pixelW),
		engine.IntValue(pixelH),
		engine.NumberValue(sc),
		moejs.Bool(f.Shows()),
	}

	obj := r.NewObjectFrom(st.frameTmpl, vals[:])
	obj.SetInternal(frameHandle{
		st:     st,
		f:      f,
		width:  w,
		height: h,
		scale:  sc,
		pixelW: pixelW,
		pixelH: pixelH,
	})
	return engine.ObjectValue(obj)
}

func thisFrameHandle(v engine.Value) (frameHandle, bool) {
	if !v.IsObject() {
		return frameHandle{}, false
	}
	fh, ok := v.AsObject().Internal().(frameHandle)
	return fh, ok
}

func isPlainPropsObject(v engine.Value) bool {
	if !v.IsObject() {
		return false
	}
	o := v.AsObject()
	if engine.IsArray(v) || o.IsCallable() {
		return false
	}
	if _, hasKind := o.GetOwnDataValue(kKind); hasKind {
		return false
	}
	return true
}

func argAt(args []engine.Value, idx int) engine.Value {
	if idx < 0 || idx >= len(args) {
		return engine.Undefined()
	}
	return args[idx]
}

func argFloat(r *engine.Realm, args []engine.Value, idx int, def float64) (float64, error) {
	if idx >= len(args) || args[idx].IsUndefined() {
		return def, nil
	}
	if args[idx].IsNumber() {
		return args[idx].AsNumber(), nil
	}
	return r.ToNumber(args[idx])
}

func requireString(r *engine.Realm, v engine.Value, msg string) (string, error) {
	if !v.IsString() {
		return "", r.TypeError("%s", msg)
	}
	return v.AsString().GoString(), nil
}

func extractFloatSlice(r *engine.Realm, v engine.Value) ([]float64, error) {
	return extractFloatSliceInto(r, v, nil)
}

// extractFloatSliceInto appends JS array numbers into dst (often stack-backed)
// to avoid heap allocations in hot per-frame interpolate/padding/radius calls.
func extractFloatSliceInto(r *engine.Realm, v engine.Value, dst []float64) ([]float64, error) {
	if !engine.IsArray(v) {
		return nil, fmt.Errorf("not an array")
	}
	arr := v.AsObject()
	n := int(arr.ArrayLength())
	if cap(dst) < n {
		dst = make([]float64, n)
	} else {
		dst = dst[:n]
	}
	if arr.IsDenseArray() {
		elems := arr.Elements()
		for i := 0; i < n && i < len(elems); i++ {
			ev := elems[i]
			if ev.IsNumber() {
				dst[i] = ev.AsNumber()
			} else {
				f, err := r.ToNumber(ev)
				if err != nil {
					return nil, err
				}
				dst[i] = f
			}
		}
		return dst, nil
	}
	for i := 0; i < n; i++ {
		ev, err := arr.GetIndex(r, uint32(i))
		if err != nil {
			return nil, err
		}
		f, err := r.ToNumber(ev)
		if err != nil {
			return nil, err
		}
		dst[i] = f
	}
	return dst, nil
}

func extractColorSlice(r *engine.Realm, v engine.Value) ([]style.Color, error) {
	if !engine.IsArray(v) {
		return nil, fmt.Errorf("colors must be an array")
	}
	arr := v.AsObject()
	n := arr.ArrayLength()
	out := make([]style.Color, n)
	for i := uint32(0); i < n; i++ {
		ev, err := arr.GetIndex(r, i)
		if err != nil {
			return nil, err
		}
		if !ev.IsString() {
			return nil, fmt.Errorf("color at index %d must be a string", i)
		}
		c, err := color.Parse(ev.AsString().GoString())
		if err != nil {
			return nil, err
		}
		out[i] = c
	}
	return out, nil
}

func extractFloat32Samples(r *engine.Realm, v engine.Value) ([]float32, error) {
	if !v.IsObject() {
		return nil, r.TypeError("samples must be Float32Array or number[]")
	}
	obj := v.AsObject()
	if obj.ClassName() == "Float32Array" {
		if raw, ok := obj.BufferData(); ok && len(raw)%4 == 0 {
			n := len(raw) / 4
			out := make([]float32, n)
			for i := range n {
				bits := uint32(raw[4*i]) | uint32(raw[4*i+1])<<8 | uint32(raw[4*i+2])<<16 | uint32(raw[4*i+3])<<24
				out[i] = math.Float32frombits(bits)
			}
			return out, nil
		}
	}
	if engine.IsArray(v) {
		fs, err := extractFloatSlice(r, v)
		if err != nil {
			return nil, err
		}
		out := make([]float32, len(fs))
		for i, x := range fs {
			out[i] = float32(x)
		}
		return out, nil
	}
	return nil, r.TypeError("samples must be Float32Array or number[]")
}

func extractEasing(r *engine.Realm, v engine.Value) (ui.Easing, bool) {
	if v.IsNullish() {
		return nil, false
	}
	if v.IsString() {
		switch strings.ToLower(v.AsString().GoString()) {
		case "linear":
			return ui.Linear, true
		case "in", "easein", "ease-in":
			return ui.EaseIn, true
		case "out", "easeout", "ease-out":
			return ui.EaseOut, true
		case "inout", "easeinout", "ease-in-out":
			return ui.EaseInOut, true
		case "bounce":
			return ui.Bounce(ui.EaseInOut), true
		}
		return nil, false
	}
	if v.IsObject() {
		obj := v.AsObject()
		if fd := obj.FunctionData(); fd != nil {
			if eh, ok := fd.Data().(easingHandle); ok {
				return eh.fn, true
			}
		}
		if obj.IsCallable() {
			return func(t float32) float32 {
				arg := [1]engine.Value{engine.NumberValue(float64(t))}
				res, err := r.CallObject(obj, engine.Undefined(), arg[:])
				if err != nil || !res.IsNumber() {
					return t
				}
				return float32(res.AsNumber())
			}, true
		}
	}
	return nil, false
}

func parseExtrapolate(v engine.Value) render.Extrapolate {
	if !v.IsString() {
		return render.Clamp
	}
	switch strings.ToLower(v.AsString().GoString()) {
	case "extend":
		return render.Extend
	case "identity":
		return render.Identity
	default:
		return render.Clamp
	}
}

func parseInterpolationOpts(r *engine.Realm, v engine.Value) (render.Interpolation, error) {
	var opt render.Interpolation
	if !v.IsObject() {
		return opt, nil
	}
	o := v.AsObject()
	if ev, ok := o.GetOwnDataValue(kEasing); ok && !ev.IsNullish() {
		if e, ok := extractEasing(r, ev); ok {
			opt.Easing = e
		}
	}
	if ex, ok := o.GetOwnDataValue(kExtrapolate); ok && !ex.IsNullish() {
		e := parseExtrapolate(ex)
		opt.Left, opt.Right = e, e
	}
	if exL, ok := o.GetOwnDataValue(kExtrapolateLeft); ok && !exL.IsNullish() {
		opt.Left = parseExtrapolate(exL)
	}
	if exR, ok := o.GetOwnDataValue(kExtrapolateRight); ok && !exR.IsNullish() {
		opt.Right = parseExtrapolate(exR)
	}
	return opt, nil
}

func extractTimeForSpring(r *engine.Realm, first, opts engine.Value) (float64, error) {
	if fh, ok := thisFrameHandle(first); ok {
		return fh.f.Seconds(), nil
	}
	if first.IsNumber() {
		fps := 30.0
		if opts.IsObject() {
			if fv, ok := opts.AsObject().GetOwnDataValue(kFPS); ok && fv.IsNumber() && fv.AsNumber() > 0 {
				fps = fv.AsNumber()
			}
		}
		return first.AsNumber() / fps, nil
	}
	return 0, r.TypeError("spring expects a Frame or frame number as first argument")
}

func parseSpringOptions(r *engine.Realm, optsVal, frameVal engine.Value) (sp ui.SpringOptions, delayFrames, fps float64) {
	sp = ui.Snappy.Spring
	fps = 30.0
	if fh, ok := thisFrameHandle(frameVal); ok && fh.f.FPS > 0 {
		fps = fh.f.FPS
	}
	if optsVal.IsString() {
		switch strings.ToLower(optsVal.AsString().GoString()) {
		case "smooth":
			return ui.Smooth.Spring, 0, fps
		case "snappy":
			return ui.Snappy.Spring, 0, fps
		case "bouncy":
			return ui.Bouncy.Spring, 0, fps
		}
		return sp, 0, fps
	}
	if !optsVal.IsObject() {
		return sp, 0, fps
	}
	o := optsVal.AsObject()
	hasPhysical := false
	if v, ok := o.GetOwnDataValue(kMass); ok && v.IsNumber() {
		sp.Mass = v.AsNumber()
		hasPhysical = true
	}
	if v, ok := o.GetOwnDataValue(kStiffness); ok && v.IsNumber() {
		sp.Stiffness = v.AsNumber()
		hasPhysical = true
	}
	if v, ok := o.GetOwnDataValue(kDamping); ok && v.IsNumber() {
		sp.Damping = v.AsNumber()
		hasPhysical = true
	}
	if hasPhysical {
		sp.Duration = 0
		sp.Bounce = 0
		if sp.Mass == 0 {
			sp.Mass = 1
		}
		if sp.Stiffness == 0 {
			sp.Stiffness = 180
		}
		if sp.Damping == 0 {
			sp.Damping = 18
		}
	} else {
		if v, ok := o.GetOwnDataValue(kDuration); ok && v.IsNumber() {
			sp.Duration = time.Duration(v.AsNumber() * float64(time.Second))
		}
		if v, ok := o.GetOwnDataValue(kBounce); ok && v.IsNumber() {
			sp.Bounce = v.AsNumber()
		}
	}
	if v, ok := o.GetOwnDataValue(kVelocity); ok && v.IsNumber() {
		sp.Velocity = float32(v.AsNumber())
	}
	if v, ok := o.GetOwnDataValue(kPrecision); ok && v.IsNumber() {
		sp.Precision = v.AsNumber()
	}
	if v, ok := o.GetOwnDataValue(kDelay); ok && v.IsNumber() {
		delayFrames = v.AsNumber()
	}
	if v, ok := o.GetOwnDataValue(kFPS); ok && v.IsNumber() && v.AsNumber() > 0 {
		fps = v.AsNumber()
	}
	return sp, delayFrames, fps
}

func parseGradientStops(r *engine.Realm, v engine.Value) ([]ui.GradientStop, error) {
	if !engine.IsArray(v) {
		return nil, fmt.Errorf("stops must be an array")
	}
	arr := v.AsObject()
	n := arr.ArrayLength()
	stops := make([]ui.GradientStop, 0, n)
	for i := uint32(0); i < n; i++ {
		elem, err := arr.GetIndex(r, i)
		if err != nil {
			return nil, err
		}
		if elem.IsString() {
			c, err := color.Parse(elem.AsString().GoString())
			if err != nil {
				return nil, err
			}
			at := float32(0)
			if n > 1 {
				at = float32(i) / float32(n-1)
			}
			stops = append(stops, ui.GradientStop{Color: c, At: at})
			continue
		}
		if engine.IsArray(elem) {
			pair := elem.AsObject()
			cVal, _ := pair.GetIndex(r, 0)
			aVal, _ := pair.GetIndex(r, 1)
			if !cVal.IsString() {
				return nil, fmt.Errorf("gradient stop color must be a string")
			}
			c, err := color.Parse(cVal.AsString().GoString())
			if err != nil {
				return nil, err
			}
			at := float32(0)
			if aVal.IsNumber() {
				at = float32(aVal.AsNumber())
			}
			stops = append(stops, ui.GradientStop{Color: c, At: at})
			continue
		}
		if elem.IsObject() {
			eo := elem.AsObject()
			cVal, ok := eo.GetOwnDataValue(kColor)
			if !ok || !cVal.IsString() {
				return nil, fmt.Errorf("gradient stop missing string color")
			}
			c, err := color.Parse(cVal.AsString().GoString())
			if err != nil {
				return nil, err
			}
			at := float32(0)
			if aVal, ok := eo.GetOwnDataValue(kAt); ok && aVal.IsNumber() {
				at = float32(aVal.AsNumber())
			} else if n > 1 {
				at = float32(i) / float32(n-1)
			}
			stops = append(stops, ui.GradientStop{Color: c, At: at})
		}
	}
	return stops, nil
}

func parseLinearGradient(r *engine.Realm, v engine.Value) (ui.LinearGradient, error) {
	var g ui.LinearGradient
	if !v.IsObject() {
		return g, fmt.Errorf("linearGradient expects an options object")
	}
	o := v.AsObject()
	if fv, ok := o.GetOwnDataValue(kFrom); ok && fv.IsString() {
		c, err := color.Parse(fv.AsString().GoString())
		if err != nil {
			return g, err
		}
		g.From = c
	}
	if tv, ok := o.GetOwnDataValue(kTo); ok && tv.IsString() {
		c, err := color.Parse(tv.AsString().GoString())
		if err != nil {
			return g, err
		}
		g.To = c
	}
	if av, ok := o.GetOwnDataValue(kAngle); ok && av.IsNumber() {
		g.Angle = float32(av.AsNumber())
	} else {
		g.Angle = 180
	}
	if sv, ok := o.GetOwnDataValue(kStart); ok && sv.IsNumber() {
		g.Start = float32(sv.AsNumber())
	}
	if ev, ok := o.GetOwnDataValue(kEnd); ok && ev.IsNumber() {
		g.End = float32(ev.AsNumber())
	}
	if ov, ok := o.GetOwnDataValue(kOklab); ok {
		g.Oklab = engine.ToBoolean(ov)
	}
	if stv, ok := o.GetOwnDataValue(kStops); ok && !stv.IsNullish() {
		stops, err := parseGradientStops(r, stv)
		if err != nil {
			return g, err
		}
		g.Stops = stops
	}
	return g, nil
}

func parseRadialGradient(r *engine.Realm, v engine.Value) (ui.RadialGradient, error) {
	var g ui.RadialGradient
	if !v.IsObject() {
		return g, fmt.Errorf("radialGradient expects an options object")
	}
	o := v.AsObject()
	if stv, ok := o.GetOwnDataValue(kStops); ok && !stv.IsNullish() {
		stops, err := parseGradientStops(r, stv)
		if err != nil {
			return g, err
		}
		g.Stops = stops
	} else {
		if fv, ok := o.GetOwnDataValue(kFrom); ok && fv.IsString() {
			if tv, ok2 := o.GetOwnDataValue(kTo); ok2 && tv.IsString() {
				c1, err1 := color.Parse(fv.AsString().GoString())
				c2, err2 := color.Parse(tv.AsString().GoString())
				if err1 != nil {
					return g, err1
				}
				if err2 != nil {
					return g, err2
				}
				g.Stops = []ui.GradientStop{{Color: c1, At: 0}, {Color: c2, At: 1}}
			}
		}
	}
	if cv, ok := o.GetOwnDataValue(kCenter); ok {
		g.Center = parsePoint(r, cv)
	}
	if rv, ok := o.GetOwnDataValue(kRadius); ok && rv.IsNumber() {
		g.Radius = float32(rv.AsNumber())
	}
	if ov, ok := o.GetOwnDataValue(kOklab); ok {
		g.Oklab = engine.ToBoolean(ov)
	}
	return g, nil
}

func parseConicGradient(r *engine.Realm, v engine.Value) (ui.ConicGradient, error) {
	var g ui.ConicGradient
	if !v.IsObject() {
		return g, fmt.Errorf("conicGradient expects an options object")
	}
	o := v.AsObject()
	if stv, ok := o.GetOwnDataValue(kStops); ok && !stv.IsNullish() {
		stops, err := parseGradientStops(r, stv)
		if err != nil {
			return g, err
		}
		g.Stops = stops
	}
	if cv, ok := o.GetOwnDataValue(kCenter); ok {
		g.Center = parsePoint(r, cv)
	}
	if av, ok := o.GetOwnDataValue(kAngle); ok && av.IsNumber() {
		g.Angle = float32(av.AsNumber())
	}
	if ov, ok := o.GetOwnDataValue(kOklab); ok {
		g.Oklab = engine.ToBoolean(ov)
	}
	return g, nil
}

func parseStripes(r *engine.Realm, v engine.Value) (ui.Stripes, error) {
	var g ui.Stripes
	if !v.IsObject() {
		return g, fmt.Errorf("stripes expects an options object")
	}
	o := v.AsObject()
	if cv, ok := o.GetOwnDataValue(kColor); ok && cv.IsString() {
		c, err := color.Parse(cv.AsString().GoString())
		if err != nil {
			return g, err
		}
		g.Color = c
	}
	if wv, ok := o.GetOwnDataValue(kWidth); ok && wv.IsNumber() {
		g.Width = float32(wv.AsNumber())
	} else {
		g.Width = 8
	}
	if gv, ok := o.GetOwnDataValue(kGap); ok && gv.IsNumber() {
		g.Gap = float32(gv.AsNumber())
	} else {
		g.Gap = 8
	}
	if av, ok := o.GetOwnDataValue(kAngle); ok && av.IsNumber() {
		g.Angle = float32(av.AsNumber())
	} else {
		g.Angle = 45
	}
	return g, nil
}

func parsePoint(r *engine.Realm, v engine.Value) ui.Point {
	if engine.IsArray(v) {
		arr := v.AsObject()
		x, _ := arr.GetIndex(r, 0)
		y, _ := arr.GetIndex(r, 1)
		return ui.Point{X: float32(valNumber(x, 0)), Y: float32(valNumber(y, 0))}
	}
	if v.IsObject() {
		o := v.AsObject()
		x, _ := o.GetOwnDataValue(kX)
		y, _ := o.GetOwnDataValue(kY)
		return ui.Point{X: float32(valNumber(x, 0)), Y: float32(valNumber(y, 0))}
	}
	return ui.Point{}
}

func valNumber(v engine.Value, def float64) float64 {
	if v.IsNumber() {
		return v.AsNumber()
	}
	return def
}

// goValueToJS converts decoded JSON values into moejs Values.
func goValueToJS(r *engine.Realm, v any) engine.Value {
	switch x := v.(type) {
	case nil:
		return engine.Null()
	case bool:
		return moejs.Bool(x)
	case float64:
		return engine.NumberValue(x)
	case int:
		return engine.IntValue(x)
	case int64:
		return engine.NumberValue(float64(x))
	case string:
		return engine.StringValue(engine.FromGoString(x))
	case []any:
		arr := r.NewArrayCap(len(x))
		for _, item := range x {
			arr.Push(r, goValueToJS(r, item))
		}
		return engine.ObjectValue(arr)
	case map[string]any:
		obj := r.NewObject()
		for k, val := range x {
			obj.DefineOwnDataFast(r, engine.InternKey(k), goValueToJS(r, val), propWEC)
		}
		return engine.ObjectValue(obj)
	default:
		return engine.Undefined()
	}
}
