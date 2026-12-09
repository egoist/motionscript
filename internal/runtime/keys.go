package runtime

import "github.com/MoeForge/moejs/engine"

// nodeKind identifies built-in MotionScript VNode types with an integer tag
// so per-frame tree traversal avoids string comparisons completely.
type nodeKind int32

const (
	nodeUnknown nodeKind = iota
	nodeFragment
	nodeBox
	nodeColumn
	nodeRow
	nodeStack
	nodeLayer
	nodeGrid
	nodeSpacer
	nodeDivider
	nodeText
	nodeRichText
	nodeImage
	nodeSVG
	nodeIcon
	nodePath
	nodeCanvas
	nodeCode
	nodeMarkdown
	nodeShader
	nodeSequence
	nodeAudio
	// Interactive / native UI showcase widgets
	nodeButton
	nodePrimaryButton
	nodeBadge
	nodeSwitch
	nodeSlider
	nodeProgressBar
	nodeSpinner
)

var nodeKindByTag = map[string]nodeKind{
	"fragment":      nodeFragment,
	"box":           nodeBox,
	"div":           nodeBox,
	"column":        nodeColumn,
	"col":           nodeColumn,
	"row":           nodeRow,
	"stack":         nodeStack,
	"zstack":        nodeStack,
	"layer":         nodeLayer,
	"grid":          nodeGrid,
	"spacer":        nodeSpacer,
	"divider":       nodeDivider,
	"hr":            nodeDivider,
	"text":          nodeText,
	"span":          nodeText,
	"p":             nodeText,
	"richtext":      nodeRichText,
	"image":         nodeImage,
	"img":           nodeImage,
	"svg":           nodeSVG,
	"icon":          nodeIcon,
	"path":          nodePath,
	"canvas":        nodeCanvas,
	"code":          nodeCode,
	"markdown":      nodeMarkdown,
	"shader":        nodeShader,
	"sequence":      nodeSequence,
	"audio":         nodeAudio,
	"button":        nodeButton,
	"primarybutton": nodePrimaryButton,
	"badge":         nodeBadge,
	"switch":        nodeSwitch,
	"slider":        nodeSlider,
	"progressbar":   nodeProgressBar,
	"spinner":       nodeSpinner,
}

// Pre-interned moejs PropertyKeys for zero-allocation hot-loop property lookups.
var (
	// Virtual module binding & VNode keys
	kBinding  = engine.InternKey("binding")
	kURL      = engine.InternKey("url")
	kDirname  = engine.InternKey("dirname")
	kFilename = engine.InternKey("filename")
	kKind     = engine.InternKey("$$kind")
	kProps    = engine.InternKey("props")
	kChildren = engine.InternKey("children")
	kAsset    = engine.InternKey("__asset")
	kID       = engine.InternKey("id")

	// Composition config keys
	kWidth        = engine.InternKey("width")
	kHeight       = engine.InternKey("height")
	kFPS          = engine.InternKey("fps")
	kFrames       = engine.InternKey("frames")
	kDuration     = engine.InternKey("duration")
	kScale        = engine.InternKey("scale")
	kBackground   = engine.InternKey("background")
	kTransparent  = engine.InternKey("transparent")
	kDark         = engine.InternKey("dark")
	kLocale       = engine.InternKey("locale")
	kMotionBlur   = engine.InternKey("motionBlur")
	kSamples      = engine.InternKey("samples")
	kShutter      = engine.InternKey("shutter")
	kDefaultProps = engine.InternKey("defaultProps")
	kRender       = engine.InternKey("render")
	kDefault      = engine.InternKey("default")

	// Frame object keys
	kIndex       = engine.InternKey("index")
	kExact       = engine.InternKey("exact")
	kTime        = engine.InternKey("time")
	kSeconds     = engine.InternKey("seconds")
	kProgress    = engine.InternKey("progress")
	kCount       = engine.InternKey("count")
	kPixelWidth  = engine.InternKey("pixelWidth")
	kPixelHeight = engine.InternKey("pixelHeight")
	kShows       = engine.InternKey("shows")

	// Animation option keys
	kEasing           = engine.InternKey("easing")
	kExtrapolate      = engine.InternKey("extrapolate")
	kExtrapolateLeft  = engine.InternKey("extrapolateLeft")
	kExtrapolateRight = engine.InternKey("extrapolateRight")
	kBounce           = engine.InternKey("bounce")
	kMass             = engine.InternKey("mass")
	kStiffness        = engine.InternKey("stiffness")
	kDamping          = engine.InternKey("damping")
	kPrecision        = engine.InternKey("precision")
	kVelocity         = engine.InternKey("velocity")
	kDelay            = engine.InternKey("delay")

	// Gradient & asset keys
	kFrom       = engine.InternKey("from")
	kTo         = engine.InternKey("to")
	kAngle      = engine.InternKey("angle")
	kStart      = engine.InternKey("start")
	kEnd        = engine.InternKey("end")
	kOklab      = engine.InternKey("oklab")
	kStops      = engine.InternKey("stops")
	kCenter     = engine.InternKey("center")
	kRadius     = engine.InternKey("radius")
	kColor      = engine.InternKey("color")
	kAt         = engine.InternKey("at")
	kGap        = engine.InternKey("gap")
	kSampleRate = engine.InternKey("sampleRate")
	kChannels   = engine.InternKey("channels")
	kPath       = engine.InternKey("path")

	// Style & element prop keys
	kStyle            = engine.InternKey("style")
	kKey              = engine.InternKey("key")
	kSize             = engine.InternKey("size")
	kMinWidth         = engine.InternKey("minWidth")
	kMinHeight        = engine.InternKey("minHeight")
	kMaxWidth         = engine.InternKey("maxWidth")
	kMaxHeight        = engine.InternKey("maxHeight")
	kAspectRatio      = engine.InternKey("aspectRatio")
	kPadding          = engine.InternKey("padding")
	kPaddingX         = engine.InternKey("paddingX")
	kPaddingY         = engine.InternKey("paddingY")
	kPaddingTop       = engine.InternKey("paddingTop")
	kPaddingRight     = engine.InternKey("paddingRight")
	kPaddingBottom    = engine.InternKey("paddingBottom")
	kPaddingLeft      = engine.InternKey("paddingLeft")
	kMargin           = engine.InternKey("margin")
	kMarginX          = engine.InternKey("marginX")
	kMarginY          = engine.InternKey("marginY")
	kMarginTop        = engine.InternKey("marginTop")
	kMarginRight      = engine.InternKey("marginRight")
	kMarginBottom     = engine.InternKey("marginBottom")
	kMarginLeft       = engine.InternKey("marginLeft")
	kGapX             = engine.InternKey("gapX")
	kGapY             = engine.InternKey("gapY")
	kDirection        = engine.InternKey("direction")
	kReverse          = engine.InternKey("reverse")
	kWrap             = engine.InternKey("wrap")
	kGrow             = engine.InternKey("grow")
	kShrink           = engine.InternKey("shrink")
	kBasis            = engine.InternKey("basis")
	kOrder            = engine.InternKey("order")
	kAlign            = engine.InternKey("align")
	kAlignItems       = engine.InternKey("alignItems")
	kJustify          = engine.InternKey("justify")
	kJustifyContent   = engine.InternKey("justifyContent")
	kAlignSelf        = engine.InternKey("alignSelf")
	kAlignContent     = engine.InternKey("alignContent")
	kJustifyItems     = engine.InternKey("justifyItems")
	kJustifySelf      = engine.InternKey("justifySelf")
	kColumns          = engine.InternKey("columns")
	kRows             = engine.InternKey("rows")
	kColSpan          = engine.InternKey("colSpan")
	kRowSpan          = engine.InternKey("rowSpan")
	kColStart         = engine.InternKey("colStart")
	kRowStart         = engine.InternKey("rowStart")
	kPosition         = engine.InternKey("position")
	kTop              = engine.InternKey("top")
	kRight            = engine.InternKey("right")
	kBottom           = engine.InternKey("bottom")
	kLeft             = engine.InternKey("left")
	kInset            = engine.InternKey("inset")
	kZIndex           = engine.InternKey("zIndex")
	kBg               = engine.InternKey("bg")
	kBackgroundColor  = engine.InternKey("backgroundColor")
	kGradient         = engine.InternKey("gradient")
	kBorderGradient   = engine.InternKey("borderGradient")
	kBorderWidth      = engine.InternKey("borderWidth")
	kBorderColor      = engine.InternKey("borderColor")
	kBorderStyle      = engine.InternKey("borderStyle")
	kBorder           = engine.InternKey("border")
	kBorderRadius     = engine.InternKey("borderRadius")
	kShadow           = engine.InternKey("shadow")
	kBoxShadow        = engine.InternKey("boxShadow")
	kX                = engine.InternKey("x")
	kY                = engine.InternKey("y")
	kZ                = engine.InternKey("z")
	kTranslateX       = engine.InternKey("translateX")
	kTranslateY       = engine.InternKey("translateY")
	kTranslateZ       = engine.InternKey("translateZ")
	kScaleX           = engine.InternKey("scaleX")
	kScaleY           = engine.InternKey("scaleY")
	kRotate           = engine.InternKey("rotate")
	kRotateX          = engine.InternKey("rotateX")
	kRotateY          = engine.InternKey("rotateY")
	kSkewX            = engine.InternKey("skewX")
	kSkewY            = engine.InternKey("skewY")
	kPerspective      = engine.InternKey("perspective")
	kOriginX          = engine.InternKey("originX")
	kOriginY          = engine.InternKey("originY")
	kOrigin           = engine.InternKey("origin")
	kBackfaceHidden   = engine.InternKey("backfaceHidden")
	kTransforms       = engine.InternKey("transforms")
	kOpacity          = engine.InternKey("opacity")
	kOverflow         = engine.InternKey("overflow")
	kClipInset        = engine.InternKey("clipInset")
	kBlur             = engine.InternKey("blur")
	kBackdropBlur     = engine.InternKey("backdropBlur")
	kBackdropBlurMask = engine.InternKey("backdropBlurMask")
	kGlass            = engine.InternKey("glass")
	kMask             = engine.InternKey("mask")
	kHidden           = engine.InternKey("hidden")
	kInvisible        = engine.InternKey("invisible")
	kCache            = engine.InternKey("cache")
	kFont             = engine.InternKey("font")
	kFontFamily       = engine.InternKey("fontFamily")
	kFontSize         = engine.InternKey("fontSize")
	kFontWeight       = engine.InternKey("fontWeight")
	kItalic           = engine.InternKey("italic")
	kTextColor        = engine.InternKey("textColor")
	kTextBackground   = engine.InternKey("textBackground")
	kTextAlign        = engine.InternKey("textAlign")
	kLineHeight       = engine.InternKey("lineHeight")
	kFixedLineHeight  = engine.InternKey("fixedLineHeight")
	kLetterSpacing    = engine.InternKey("letterSpacing")
	kMaxLines         = engine.InternKey("maxLines")
	kNoWrap           = engine.InternKey("noWrap")
	kSingleLine       = engine.InternKey("singleLine")
	kEllipsis         = engine.InternKey("ellipsis")
	kBalance          = engine.InternKey("balance")
	kUnderline        = engine.InternKey("underline")
	kStrikethrough    = engine.InternKey("strikethrough")
	kFontFeatures     = engine.InternKey("fontFeatures")
	kTextShadow       = engine.InternKey("textShadow")
	kTextStroke       = engine.InternKey("textStroke")

	// Element-specific props
	kSrc            = engine.InternKey("src")
	kFit            = engine.InternKey("fit")
	kObjectPosition = engine.InternKey("objectPosition")
	kGrayscale      = engine.InternKey("grayscale")
	kD              = engine.InternKey("d")
	kFill           = engine.InternKey("fill")
	kStroke         = engine.InternKey("stroke")
	kStrokeWidth    = engine.InternKey("strokeWidth")
	kStrokeCap      = engine.InternKey("strokeCap")
	kStrokeJoin     = engine.InternKey("strokeJoin")
	kDash           = engine.InternKey("dash")
	kDashOffset     = engine.InternKey("dashOffset")
	kTrim           = engine.InternKey("trim")
	kFillRule       = engine.InternKey("fillRule")
	kDraw           = engine.InternKey("draw")
	kCode           = engine.InternKey("code")
	kLanguage       = engine.InternKey("language")
	kLang           = engine.InternKey("lang")
	kHighlightLines = engine.InternKey("highlightLines")
	kLineNumbers    = engine.InternKey("lineNumbers")
	kContent        = engine.InternKey("content")
	kSource         = engine.InternKey("source")
	kUniforms       = engine.InternKey("uniforms")
	kVolume         = engine.InternKey("volume")
	kLoop           = engine.InternKey("loop")
	kValue          = engine.InternKey("value")
	kChecked        = engine.InternKey("checked")
	kLabel          = engine.InternKey("label")
	kMin            = engine.InternKey("min")
	kMax            = engine.InternKey("max")
	kSpread         = engine.InternKey("spread")
	kTint           = engine.InternKey("tint")
	kClarity        = engine.InternKey("clarity")
	kGlassStyle     = engine.InternKey("glassStyle")
	kPercent        = engine.InternKey("percent")
)
