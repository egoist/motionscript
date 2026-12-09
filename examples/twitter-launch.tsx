import { Audio, Box, Code, Column, Row, SVG, Spacer, Stack, Text, defineVideo, synthSound } from "motionscript"

// A calm, 22-second 4:5 launch video for X: light page, plain type,
// simple fades. Nothing moves unless it means something.
//
//   mos render examples/twitter-launch.tsx              # English
//   mos render examples/twitter-launch.tsx --export zh  # 简体中文

// ─── Format & scenes ─────────────────────────────────────────────────────────

const FPS = 60
const W = 540 // layout DIPs; rendered at 2x → 1080 × 1350
const H = 675

const SC = {
  intro: [0, 3.5],
  deps: [3.5, 7.5],
  code: [7.5, 14],
  speed: [14, 17.5],
  outro: [17.5, 22.5],
} as const
const END = SC.outro[1]
const FADE = 0.35 // scene crossfade

// ─── Style ───────────────────────────────────────────────────────────────────

const PAGE = "#FBFAF7"
const CARD = "#FFFFFF"
const LINE = "#E9E6E0"
const INK = "#18181B"
const MUTED = "#71717A"
const ORANGE = "#F97316"
const GREEN = "#16A34A"
const MONO = "Menlo, SF Mono, monospace"
const MARGIN = 40

// ─── Copy ────────────────────────────────────────────────────────────────────
// Only the video's own words are translated; code, commands and terminal
// output stay as the product prints them.

const en = {
  font: "SF Pro Display, Inter, system-ui, sans-serif",
  track: (px: number) => px, // display tracking: tight for Latin
  tagline: "Render videos from TSX.",
  depsTitle: "Zero dependencies.",
  depsSub: "Everything ships in a single binary.",
  notNeeded: "Not needed",
  codeTitle: "Write it in TSX.",
  codeSub: "Layout, springs and timing are just code.",
  speedLine: "to render 6 seconds of 1080p video with audio.",
  features: ["GPU rendering on Metal, Direct3D 11 and Vulkan", "Motion blur and audio mixing", "Live preview with hot reload"],
}

const zhCopy: typeof en = {
  font: "PingFang SC, SF Pro Display, system-ui, sans-serif",
  track: () => 0, // no negative tracking for CJK
  tagline: "用 TSX 渲染视频。",
  depsTitle: "零依赖。",
  depsSub: "一个二进制文件，下载即用。",
  notNeeded: "不需要",
  codeTitle: "用 TSX 来写。",
  codeSub: "布局、弹簧动画和时间轴，都只是代码。",
  speedLine: "就能渲染 6 秒带音频的 1080p 视频。",
  features: ["GPU 渲染，支持 Metal、Direct3D 11 和 Vulkan", "运动模糊与音频混音", "实时预览，保存即热重载"],
}

type Copy = typeof en

// ─── Motion helpers ──────────────────────────────────────────────────────────

const clamp01 = (x: number) => Math.min(1, Math.max(0, x))
const prog = (t: number, a: number, b: number) => clamp01((t - a) / (b - a))
const outCubic = (p: number) => 1 - Math.pow(1 - p, 3)

// The one entrance: fade in while rising 10 DIPs.
function enter(t: number, at: number) {
  const p = outCubic(prog(t, at, at + 0.6))
  return { opacity: p, y: (1 - p) * 10 }
}

// A scene fades in at its start and out at its end, on the same page color.
function Scene(props: { t: number; range: readonly [number, number]; first?: boolean; last?: boolean; children?: any }) {
  const { t, range, first, last, children } = props
  const [A, B] = range
  if (t < A || t >= B) return null
  const opacity = (first ? 1 : prog(t, A, A + FADE)) * (last ? 1 : 1 - prog(t, B - FADE, B))
  return (
    <Stack position="absolute" left={0} top={0} width={W} height={H} opacity={opacity}>
      {children}
    </Stack>
  )
}

// A heading and the line under it.
function Heading({ c, title, sub }: { c: Copy; title: string; sub: string }) {
  return (
    <Column gap={8}>
      <Text font={c.font} fontSize={40} fontWeight="semibold" color={INK} letterSpacing={c.track(-1)}>
        {title}
      </Text>
      <Text font={c.font} fontSize={19} color={MUTED}>
        {sub}
      </Text>
    </Column>
  )
}

// ─── Sound: one soft pad under the whole video ───────────────────────────────

const midi = (m: number) => 440 * Math.pow(2, (m - 69) / 12)
const CHORDS = [
  [53, 57, 60, 64],
  [55, 59, 62, 67],
  [57, 60, 64, 67],
  [52, 55, 59, 64],
]
const pad = synthSound(END, (t) => {
  const bar = Math.floor(t / 2.5)
  const inBar = t - bar * 2.5
  const ch = CHORDS[bar % CHORDS.length]
  let s = 0
  for (let k = 0; k < ch.length; k++) s += Math.sin(2 * Math.PI * midi(ch[k]) * t)
  const env = Math.min(inBar / 0.4, 1) * (0.8 + 0.2 * Math.exp(-inBar))
  const master = Math.min(t / 1.5, 1) * Math.min((END - t) / 2, 1)
  return 0.03 * s * env * master
}, 22050)

// ─── Scenes ──────────────────────────────────────────────────────────────────

function Intro({ t, c }: { t: number; c: Copy }) {
  const A = SC.intro[0]
  return (
    <Column width={W} height={H} align="center" justify="center" gap={18}>
      <Box {...enter(t, A + 0.2)}>
        <SVG src="../assets/icon.svg" width={88} height={88} />
      </Box>
      <Column align="center" gap={8} {...enter(t, A + 0.45)}>
        <Text font={en.font} fontSize={44} fontWeight="semibold" color={INK} letterSpacing={-1.2}>
          MotionScript
        </Text>
        <Text font={c.font} fontSize={20} color={MUTED}>
          {c.tagline}
        </Text>
      </Column>
    </Column>
  )
}

const NOT_NEEDED = ["Node.js", "Chromium", "FFmpeg"]

function Deps({ t, c }: { t: number; c: Copy }) {
  const A = SC.deps[0]
  return (
    <Column width={W} height={H} padding={[0, MARGIN]} justify="center" gap={28}>
      <Box {...enter(t, A + 0.2)}>
        <Heading c={c} title={c.depsTitle} sub={c.depsSub} />
      </Box>
      <Column width="100%">
        {NOT_NEEDED.map((name, i) => (
          <Row width="100%" paddingY={15} align="center" borderColor={LINE} borderWidth={[1, 0, 0, 0]} {...enter(t, A + 0.6 + i * 0.15)}>
            <Text font={en.font} fontSize={22} fontWeight="medium" color={INK}>
              {name}
            </Text>
            <Spacer />
            <Text font={c.font} fontSize={17} color={MUTED}>
              {c.notNeeded}
            </Text>
          </Row>
        ))}
        <Row width="100%" paddingY={15} align="center" borderColor={LINE} borderWidth={[1, 0, 1, 0]} {...enter(t, A + 1.05)}>
          <Text font={MONO} fontSize={20} fontWeight="bold" color={ORANGE}>
            mos
          </Text>
          <Spacer />
          <Text font={en.font} fontSize={17} color={INK}>
            macOS · Linux · Windows
          </Text>
        </Row>
      </Column>
    </Column>
  )
}

const CODE = `import {
  defineVideo, Column, Text, spring,
} from "motionscript"

export default defineVideo({
  width: 1080, height: 1350, fps: 60,
  duration: "6s",
  render(frame) {
    const s = spring(frame, "bouncy")
    return (
      <Column align="center" justify="center">
        <Text fontSize={72} scale={s}>Hello</Text>
      </Column>
    )
  },
})`

function CodeScene({ t, c }: { t: number; c: Copy }) {
  const A = SC.code[0]
  const run = A + 2.4 // the command appears
  const pct = prog(t, run + 0.5, run + 1.7)
  const done = pct >= 1
  return (
    <Column width={W} height={H} padding={[0, MARGIN]} justify="center" gap={24}>
      <Box {...enter(t, A + 0.2)}>
        <Heading c={c} title={c.codeTitle} sub={c.codeSub} />
      </Box>
      <Box width="100%" {...enter(t, A + 0.6)}>
        <Code code={CODE} language="tsx" fontSize={12.5} radius={14} padding={[16, 18]} />
      </Box>
      <Column width="100%" padding={[16, 18]} gap={12} radius={14} background={CARD} border={`1px solid ${LINE}`} {...enter(t, run)}>
        <Row width="100%" align="center" gap={10}>
          <Text font={MONO} fontSize={15} color={MUTED}>
            $
          </Text>
          <Text font={MONO} fontSize={15} color={INK}>
            mos render video.tsx
          </Text>
          <Spacer />
          <Text font={MONO} fontSize={14} color={done ? GREEN : MUTED} fontFeatures="tnum">
            {done ? "Done" : `${Math.floor(pct * 100)}%`}
          </Text>
        </Row>
        <Box width="100%" height={4} radius={2} background={LINE}>
          <Box width={`${Math.max(0.5, pct * 100)}%`} height={4} radius={2} background={done ? GREEN : ORANGE} />
        </Box>
        <Text font={MONO} fontSize={13} color={done ? INK : MUTED} fontFeatures="tnum">
          {done ? "✓ video.mp4 · 1080×1350 · 6.0s" : `frame ${Math.floor(pct * 360)} / 360`}
        </Text>
      </Column>
    </Column>
  )
}

// Measured: `mos render examples/hello.tsx` (6 s, 1080p30 + audio) on an Apple M5.
function Speed({ t, c }: { t: number; c: Copy }) {
  const A = SC.speed[0]
  return (
    <Column width={W} height={H} padding={[0, MARGIN]} justify="center" gap={30}>
      <Column gap={6} {...enter(t, A + 0.2)}>
        <Text font={en.font} fontSize={96} fontWeight="semibold" color={INK} letterSpacing={-4} lineHeight={1}>
          0.89s
        </Text>
        <Text font={c.font} fontSize={20} color={INK}>
          {c.speedLine}
        </Text>
        <Text font={MONO} fontSize={12} color={MUTED}>
          examples/hello.tsx · Apple M5
        </Text>
      </Column>
      <Column width="100%">
        {c.features.map((f, i) => (
          <Row width="100%" paddingY={14} gap={12} align="center" borderColor={LINE} borderWidth={[1, 0, i === c.features.length - 1 ? 1 : 0, 0]} {...enter(t, A + 0.7 + i * 0.15)}>
            <Box width={6} height={6} radius={3} background={ORANGE} />
            <Text font={c.font} fontSize={18} color={INK}>
              {f}
            </Text>
          </Row>
        ))}
      </Column>
    </Column>
  )
}

const COMMANDS = ["mos init my-video", "mos preview video.tsx", "mos render video.tsx"]

function Outro({ t }: { t: number }) {
  const A = SC.outro[0]
  return (
    <Column width={W} height={H} padding={[0, MARGIN]} align="center" justify="center" gap={26}>
      <Column align="center" gap={14} {...enter(t, A + 0.2)}>
        <SVG src="../assets/icon.svg" width={72} height={72} />
        <Text font={en.font} fontSize={40} fontWeight="semibold" color={INK} letterSpacing={-1}>
          MotionScript
        </Text>
      </Column>
      <Column width="100%" padding={[18, 22]} gap={12} radius={14} background={CARD} border={`1px solid ${LINE}`} {...enter(t, A + 0.5)}>
        {COMMANDS.map((cmd) => (
          <Row gap={10}>
            <Text font={MONO} fontSize={16} color={MUTED}>
              $
            </Text>
            <Text font={MONO} fontSize={16} color={INK}>
              {cmd}
            </Text>
          </Row>
        ))}
      </Column>
      <Text font={en.font} fontSize={18} fontWeight="medium" color={ORANGE} {...enter(t, A + 0.8)}>
        github.com/egoist/motionscript
      </Text>
    </Column>
  )
}

// ─── Compositions ────────────────────────────────────────────────────────────

function video(c: Copy) {
  return defineVideo({
    width: 1080,
    height: 1350,
    fps: FPS,
    duration: `${END}s`,
    scale: 2, // 540 × 675 DIPs: phone-sized type
    background: PAGE,
    dark: false,
    render(frame) {
      const t = frame.exact / FPS
      return (
        <Stack width="100%" height="100%" background={PAGE}>
          <Audio src={pad} />
          <Scene t={t} range={SC.intro} first>
            <Intro t={t} c={c} />
          </Scene>
          <Scene t={t} range={SC.deps}>
            <Deps t={t} c={c} />
          </Scene>
          <Scene t={t} range={SC.code}>
            <CodeScene t={t} c={c} />
          </Scene>
          <Scene t={t} range={SC.speed}>
            <Speed t={t} c={c} />
          </Scene>
          <Scene t={t} range={SC.outro} last>
            <Outro t={t} />
          </Scene>
        </Stack>
      )
    },
  })
}

export default video(en)
export const zh = video(zhCopy)
