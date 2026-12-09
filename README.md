<img src="assets/icon.svg" width="64" height="64" alt="">

# jsframe

A single-binary, zero-dependency CLI for rendering programmatic videos from JavaScript, TypeScript, JSX, and TSX — powered by [moejs](https://github.com/MoeForge/moejs) and [MyGo](https://mygo.run)'s GPU-accelerated `plugins/render`.

No Node.js. No npm. No headless Chrome. No FFmpeg required.

## Highlights

- **Zero external dependencies**: Pure Go (`CGO_ENABLED=0`) binary with built-in GPU rendering (Metal / Direct3D 11 / Vulkan + CPU fallback), native system video encoders (AVFoundation / Media Foundation / GStreamer), image decoders (PNG, JPEG, GIF, WebP, SVG), and audio decoders (WAV, MP3, OGG Vorbis, FLAC, AAC).
- **First-class TypeScript & JSX/TSX**: Native TypeScript type stripping via `moejs` + line-preserving pure-Go JSX transpiler, multi-file ES module imports (including `.json`), and embedded `.d.ts` definitions for full IDE autocomplete.
- **High performance**: Zero-`ToGo` direct `moejs/engine.Value` tree traversal with pre-interned property keys, shared decoded asset caching across workers, isolated per-worker JS runtimes, macOS Metal zero-copy `IOSurface` encoding, and held-frame deduplication.
- **Native preview with hot reload**: `jsframe preview video.tsx` opens a native window with play/pause, timeline scrubbing, frame stepping, playback rate control, and automatic hot reload on file save.

## Install

```bash
go install github.com/egoist/jsframe/cmd/jsframe@latest
```

Or build from source:

```bash
CGO_ENABLED=0 go build -o jsframe ./cmd/jsframe
```

## Quick Start

```bash
# Scaffold starter video.tsx, tsconfig.json, and .jsframe/*.d.ts
jsframe init my-video
cd my-video

# Live interactive preview with hot reload
jsframe preview video.tsx

# Render to MP4 on GPU
jsframe render video.tsx -o out.mp4

# Capture a single frame as PNG
jsframe still video.tsx --frame 45 -o thumb.png
```

## CLI Commands

| Command | Description |
| --- | --- |
| `jsframe render <entry> [-o out.mp4]` | Render video (`.mp4`, `.mov`, `.m4v`, `.webm`) |
| `jsframe still <entry> [--frame 0] [-o frame.png]` | Render a single frame to PNG or JPEG |
| `jsframe frames <entry> [-o frames/%04d.png]` | Render an image sequence |
| `jsframe preview <entry>` | Native preview window with scrubbing & hot reload |
| `jsframe inspect <entry> [--json]` | Inspect composition dimensions, fps, duration, and exports |
| `jsframe init [dir]` | Scaffold starter project + IDE TypeScript types |
| `jsframe types [dir]` | Write/refresh `.jsframe/*.d.ts` type definitions |
| `jsframe fonts [filter]` | List installed system font families |

### Useful `render` Flags

- `-o, --output <path>` — output file path (default `<entry>.mp4`)
- `--width`, `--height`, `--fps`, `--frames`, `--duration` (`6s`, `1500ms`), `--scale` — override composition config
- `--from <n>`, `--to <n>` — render a specific frame range
- `--codec h264|hevc|prores|prores4444|vp9`
- `--bitrate <bps>` (e.g. `8M`, `5000k`), `--audio-bitrate <bps>` (e.g. `192k`)
- `--renderer auto|gpu|cpu`, `--workers <n>`
- `--encoder system|ffmpeg`, `--ffmpeg <path>`
- `--motion-blur <samples>`, `--shutter <degrees>`
- `--props '{"title":"Launch"}'` or `--props @data.json` — pass dynamic props into `render(frame, props)`
- `--export <name>` — select a named composition export
- `--cfr` — force constant frame rate
- `--watch` — re-render automatically on file changes
- `--json` / `--quiet` — machine-readable NDJSON progress or silent mode

## Authoring API (`import { ... } from "jsframe"`)

- **Composition**: `defineVideo({ width, height, fps, duration, scale, background, transparent, dark, motionBlur, defaultProps, render(frame, props) })`
- **Layout**: `Box`, `Column`, `Row`, `Stack` / `ZStack`, `Layer`, `Grid`, `Spacer`, `Divider`, `Fragment`
- **Content & Visuals**: `Text`, `RichText`, `Image`, `SVG`, `Icon`, `Path` (with `trim` reveal), `Canvas` (imperative 2D drawing), `Code` (syntax highlighted), `Markdown`, `Shader` (Kage GPU/CPU shaders), `backdropBlur`, `glass` (Liquid Glass), `linearGradient` / `radialGradient` / `conicGradient` / `stripes`
- **Native UI Widgets**: `Button`, `PrimaryButton`, `Badge`, `Switch`, `Slider`, `ProgressBar`, `Spinner`
- **Timeline & Audio**: `Sequence`, `Audio`, `frame.shift()`, `frame.loop()`
- **Animation**: `interpolate`, `interpolateColor`, `spring`, `springIn`, `ease` (`linear`, `in`, `out`, `inOut`, `cubicBezier`, `bounce`), `clamp`, `lerp`, `remap`
- **Assets**: `loadImage`, `loadSVG`, `parseSVG`, `loadSound`, `loadFont`, `createSound`, `synthSound`, `readText`, `readJSON`
