package runtime

import (
	"context"
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/motionscript/internal/assets"
	"github.com/egoist/mygo/plugins/render"
)

func TestRenderTSXStillAndAnimation(t *testing.T) {
	dir := t.TempDir()
	entry := filepath.Join(dir, "video.tsx")
	src := `import { defineVideo, Column, Box, Text, interpolate, spring, ease } from "motionscript"

export default defineVideo({
  width: 320,
  height: 180,
  fps: 30,
  duration: "1s",
  background: "#000000",
  defaultProps: { color: "#ff0000" },
  render(frame, props) {
    const x = interpolate(frame.exact, [0, 29], [0, 120], { easing: ease.out })
    const s = spring(frame, "snappy")
    return (
      <Column width="100%" height="100%" align="start" justify="center" padding={20}>
        <Box width={80} height={80} x={x} background={props.color} radius={12} opacity={Math.max(0.2, s)} />
        <Text fontSize={20} color="#ffffff">{` + "`Frame ${frame.index}`" + `}</Text>
      </Column>
    )
  },
})
`
	if err := os.WriteFile(entry, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	prog, err := CompileProgram(entry, assets.NewCache())
	if err != nil {
		t.Fatalf("CompileProgram failed: %v", err)
	}
	loaded, err := LoadComposition(prog, Overrides{
		PropsJSON: []byte(`{"color":"#22d3ee"}`),
	})
	if err != nil {
		t.Fatalf("LoadComposition failed: %v", err)
	}
	if loaded.Meta.Frames != 30 || loaded.Meta.Width != 320 || loaded.Meta.Height != 180 {
		t.Fatalf("unexpected meta: %+v", loaded.Meta)
	}

	img0, err := render.Still(loaded.Composition, 0, render.Options{Renderer: render.CPU})
	if err != nil {
		t.Fatalf("Still(0) failed: %v", err)
	}
	img20, err := render.Still(loaded.Composition, 20, render.Options{Renderer: render.CPU})
	if err != nil {
		t.Fatalf("Still(20) failed: %v", err)
	}
	if loaded.Err() != nil {
		t.Fatalf("unexpected JS error: %v", loaded.Err())
	}

	// Verify animation moved pixels between frame 0 and frame 20
	diffs := 0
	for i := range img0.Pix {
		if img0.Pix[i] != img20.Pix[i] {
			diffs++
		}
	}
	if diffs < 100 {
		t.Fatalf("expected animated difference between frame 0 and frame 20, got only %d differing bytes", diffs)
	}
}

func TestMultiFileTSAndJSONImportAndMultiWorkerFrames(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data.json"), []byte(`{"label":"MultiWorker"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "helper.ts"), []byte(`
import { Box, Text } from "motionscript"
export function Pill(text: string, opacity: number) {
  return Box({ padding: [8, 16], radius: 12, background: "#38bdf8", opacity }, Text({ color: "#020617", fontSize: 18 }, text))
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(dir, "main.ts")
	if err := os.WriteFile(entry, []byte(`
import { defineVideo, Column, interpolate } from "motionscript"
import data from "./data.json"
import { Pill } from "./helper"

export default defineVideo({
  width: 240,
  height: 120,
  fps: 30,
  frames: 8,
  background: "#0b1120",
  render(frame) {
    return Column(
      { width: "100%", height: "100%", align: "center", justify: "center" },
      Pill(data.label, interpolate(frame.exact, [0, 7], [0.2, 1])),
    )
  },
})
`), 0o644); err != nil {
		t.Fatal(err)
	}

	prog, err := CompileProgram(entry, assets.NewCache())
	if err != nil {
		t.Fatalf("CompileProgram failed: %v", err)
	}
	if len(prog.Files) != 3 {
		t.Fatalf("expected 3 compiled files, got %d: %v", len(prog.Files), prog.Files)
	}
	loaded, err := LoadComposition(prog, Overrides{})
	if err != nil {
		t.Fatalf("LoadComposition failed: %v", err)
	}

	outPattern := filepath.Join(dir, "out_%03d.png")
	ctx, cancel := loaded.BindContext(context.Background())
	defer cancel()
	if err := render.Images(ctx, loaded.Composition, outPattern, render.Options{
		Renderer: render.CPU,
		Workers:  2,
	}); err != nil {
		t.Fatalf("render.Images failed: %v", err)
	}
	if loaded.Err() != nil {
		t.Fatalf("JS runtime error: %v", loaded.Err())
	}
	for i := range 8 {
		p := filepath.Join(dir, "out_00"+string(rune('0'+i))+".png")
		info, err := os.Stat(p)
		if err != nil || info.Size() == 0 {
			t.Fatalf("missing rendered frame %s: %v", p, err)
		}
	}
}

func TestRenderVideoWithAudioCanvasPathAndCode(t *testing.T) {
	dir := t.TempDir()
	entry := filepath.Join(dir, "full.tsx")
	src := `import {
  defineVideo, Stack, Column, Sequence, Audio, Canvas, Path, Code,
  Text, linearGradient, synthSound, interpolate
} from "motionscript"

const beep = synthSound(0.25, (t) => 0.2 * Math.exp(-8 * t) * Math.sin(2 * Math.PI * 440 * t))
const grad = linearGradient({ from: "#22d3ee", to: "#a855f7", angle: 90, oklab: true })

export default defineVideo({
  width: 320,
  height: 180,
  fps: 30,
  frames: 15,
  background: "#090d16",
  render(frame) {
    const p = interpolate(frame.exact, [0, 14], [0, 1])
    return (
      <Stack width="100%" height="100%">
        <Canvas width="100%" height="100%" draw={(ctx, w, h) => {
          ctx.circle(w / 2, h / 2, 30 + p * 30, grad)
        }} />
        <Sequence from={0} duration={15}>
          <Audio src={beep} volume={0.6} />
          <Column width="100%" height="100%" align="center" justify="center" gap={8}>
            <Path width={100} height={20} d="M 0 10 L 100 10" stroke="#38bdf8" strokeWidth={3} trim={[0, p]} />
            <Code language="ts" fontSize={12} code="const x: number = 42" />
            <Text fontSize={14} color="#fff">ok</Text>
          </Column>
        </Sequence>
      </Stack>
    )
  },
})
`
	if err := os.WriteFile(entry, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	prog, err := CompileProgram(entry, assets.NewCache())
	if err != nil {
		t.Fatalf("CompileProgram failed: %v", err)
	}
	loaded, err := LoadComposition(prog, Overrides{})
	if err != nil {
		t.Fatalf("LoadComposition failed: %v", err)
	}

	outVideo := filepath.Join(dir, "out.mp4")
	ctx, cancel := loaded.BindContext(context.Background())
	defer cancel()
	err = render.Video(ctx, loaded.Composition, outVideo, render.Options{
		Renderer: render.Auto,
	})
	if errors.Is(err, errors.ErrUnsupported) {
		if _, lookErr := exec.LookPath("ffmpeg"); lookErr == nil {
			err = render.Video(ctx, loaded.Composition, outVideo, render.Options{
				Renderer: render.Auto,
				Encoder:  render.FFmpeg,
			})
		} else {
			t.Skipf("skipping video encode test (no system encoder or ffmpeg): %v", err)
		}
	}
	if err != nil {
		t.Fatalf("render.Video failed: %v", err)
	}
	if loaded.Err() != nil {
		t.Fatalf("JS runtime error: %v", loaded.Err())
	}
	info, err := os.Stat(outVideo)
	if err != nil || info.Size() < 512 {
		t.Fatalf("expected non-empty mp4 output, got stat=%v err=%v", info, err)
	}
}

func TestRuntimeErrorReportsAccurateLineNumber(t *testing.T) {
	dir := t.TempDir()
	entry := filepath.Join(dir, "boom.tsx")
	src := `import { defineVideo, Box } from "motionscript"

export default defineVideo({
  width: 160,
  height: 90,
  fps: 30,
  frames: 5,
  render(frame) {
    if (frame.index === 2) {
      throw new Error("boom on frame 2")
    }
    return <Box width="100%" height="100%" />
  },
})
`
	if err := os.WriteFile(entry, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	prog, err := CompileProgram(entry, assets.NewCache())
	if err != nil {
		t.Fatalf("CompileProgram failed: %v", err)
	}
	loaded, err := LoadComposition(prog, Overrides{})
	if err != nil {
		t.Fatalf("LoadComposition failed: %v", err)
	}

	ctx, cancel := loaded.BindContext(context.Background())
	defer cancel()
	_ = render.Frames(ctx, loaded.Composition, render.Options{Renderer: render.CPU, Workers: 1}, func(_ int, _ *image.RGBA) error {
		return nil
	})
	jsErr := loaded.Err()
	if jsErr == nil {
		t.Fatal("expected JS runtime error on frame 2")
	}
	msg := jsErr.Error()
	if !strings.Contains(msg, "boom on frame 2") || !strings.Contains(msg, ":10:") {
		t.Fatalf("expected error message with exact line 10, got:\n%s", msg)
	}
}

func TestSelfClosingElementHasNoSpuriousZeroChild(t *testing.T) {
	dir := t.TempDir()
	entry := filepath.Join(dir, "blank.tsx")
	src := `import { defineVideo, Box } from "motionscript"

export default defineVideo({
  width: 120,
  height: 80,
  fps: 30,
  frames: 1,
  background: "#000000",
  render() {
    return <Box width="100%" height="100%" background="#000000" />
  },
})
`
	if err := os.WriteFile(entry, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	prog, err := CompileProgram(entry, assets.NewCache())
	if err != nil {
		t.Fatalf("CompileProgram failed: %v", err)
	}
	loaded, err := LoadComposition(prog, Overrides{})
	if err != nil {
		t.Fatalf("LoadComposition failed: %v", err)
	}
	img, err := render.Still(loaded.Composition, 0, render.Options{Renderer: render.CPU})
	if err != nil {
		t.Fatalf("Still failed: %v", err)
	}
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0 || img.Pix[i+1] != 0 || img.Pix[i+2] != 0 {
			t.Fatalf("expected pure black pixel at offset %d, got RGB(%d,%d,%d)", i, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
		}
	}
}
