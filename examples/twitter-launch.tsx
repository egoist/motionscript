import {
  Audio,
  Box,
  Canvas,
  Code,
  Column,
  Path,
  Row,
  SVG,
  Sequence,
  Spacer,
  Stack,
  Text,
  defineVideo,
  ease,
  interpolate,
  spring,
  synthSound,
} from "motionscript"

// --- Procedural studio sound design (zero external audio files) ---

// Punchy sub-kick for hard scene cuts
const kick = synthSound(0.28, (t) => {
  const freq = 42 + 120 * Math.exp(-28 * t)
  const env = Math.exp(-11 * t) * Math.min(t / 0.002, 1)
  return 0.45 * env * Math.sin(2 * Math.PI * freq * t)
})

// Crisp tactile click for kinetic text / strikethrough hits
const tick = synthSound(0.06, (t) => {
  const env = Math.exp(-65 * t) * Math.min(t / 0.001, 1)
  return 0.28 * env * (Math.sin(2 * Math.PI * 1400 * t) + 0.5 * Math.sin(2 * Math.PI * 2600 * t))
})

// Warm ascending synth chord for finale CTA
const finaleChord = synthSound(1.6, (t) => {
  const env = Math.exp(-2.1 * t) * Math.min(t / 0.015, 1)
  const f1 = Math.sin(2 * Math.PI * 261.63 * t) // C4
  const f2 = Math.sin(2 * Math.PI * 329.63 * t) // E4
  const f3 = Math.sin(2 * Math.PI * 392.0 * t) // G4
  const f4 = Math.sin(2 * Math.PI * 523.25 * t) // C5
  return 0.16 * env * (f1 + 0.8 * f2 + 0.7 * f3 + 0.5 * f4)
})

const CARBON = "#0B0B0D"
const PAPER = "#F5F3EE"
const ORANGE = "#F97316"
const INK = "#111113"
const MUTED = "#8A8A93"

const codeSample = `import {
  defineVideo, Column, Text, spring,
} from "motionscript"

export default defineVideo({
  width: 1080, height: 1350, fps: 60,
  render(frame) {
    const s = spring(frame, "bouncy")
    return (
      <Column align="center" justify="center">
        <Text fontSize={72} scale={s}>Hello GPU</Text>
      </Column>
    )
  },
})`

const droppedTools = [
  { name: "Node.js", slashW: 230 },
  { name: "Chrome", slashW: 236 },
  { name: "FFmpeg", slashW: 238 },
  { name: "npm install", slashW: 325 },
]

export default defineVideo({
  width: 1080,
  height: 1350,
  fps: 60,
  duration: "14s", // 840 frames
  scale: 2, // 540 x 675 DIPs — ultra crisp mobile typography
  background: CARBON,
  render(frame) {
    return (
      <Stack width="100%" height="100%">
        {/* ============================================================ */}
        {/* SCENE 1: HOOK (0.0s - 2.5s | frames 0..150)                  */}
        {/* ============================================================ */}
        <Sequence from={0} duration={150}>
          {(seq) => {
            const iconS = spring(seq, { duration: 0.45, bounce: 0.28 })
            const w1 = spring(seq.shift(12), { duration: 0.42, bounce: 0.16 })
            const w2 = spring(seq.shift(22), { duration: 0.42, bounce: 0.16 })
            const w3 = spring(seq.shift(32), { duration: 0.42, bounce: 0.16 })
            const subIn = interpolate(seq.exact, [52, 72], [0, 1], { easing: ease.out })
            const barW = interpolate(seq.exact, [10, 140], [0, 444], { easing: ease.inOut })

            return (
              <Stack width="100%" height="100%" background={CARBON}>
                <Audio src={kick} volume={0.85} />
                <Audio src={tick} from={12} duration={10} volume={0.5} />
                <Audio src={tick} from={22} duration={10} volume={0.5} />
                <Audio src={tick} from={32} duration={10} volume={0.5} />

                {/* Subtle architectural grid lines */}
                <Canvas
                  width="100%"
                  height="100%"
                  draw={(ctx, w, h) => {
                    for (let x = 48; x < w; x += 111) {
                      ctx.line(x, 0, x, h, "rgba(255,255,255,0.035)", 1)
                    }
                    for (let y = 48; y < h; y += 111) {
                      ctx.line(0, y, w, y, "rgba(255,255,255,0.035)", 1)
                    }
                  }}
                />

                <Column width="100%" height="100%" padding={[48, 48]} justify="between">
                  {/* Top bar */}
                  <Row width="100%" align="center">
                    <Row gap={12} align="center" opacity={Math.min(iconS * 2, 1)}>
                      <SVG src="../assets/icon.svg" width={40} height={40} scale={0.7 + 0.3 * iconS} />
                      <Text fontSize={18} fontWeight="bold" color="#FFFFFF" letterSpacing={-0.4}>
                        MotionScript
                      </Text>
                    </Row>
                    <Spacer />
                    <Box
                      padding={[5, 11]}
                      radius={6}
                      background="rgba(249, 115, 22, 0.14)"
                      border="1px solid rgba(249, 115, 22, 0.4)"
                      opacity={Math.min(iconS * 2, 1)}
                    >
                      <Text
                        font="Menlo, SF Mono, monospace"
                        fontSize={12}
                        fontWeight="bold"
                        color={ORANGE}
                      >
                        v0.1 · NEW
                      </Text>
                    </Box>
                  </Row>

                  {/* Center giant kinetic typography */}
                  <Column gap={2}>
                    <Box overflow="clip">
                      <Text
                        fontSize={86}
                        fontWeight="black"
                        color="#FFFFFF"
                        letterSpacing={-3.5}
                        lineHeight={0.94}
                        y={90 * (1 - w1)}
                        opacity={Math.min(w1 * 2, 1)}
                      >
                        RENDER
                      </Text>
                    </Box>
                    <Box overflow="clip">
                      <Text
                        fontSize={86}
                        fontWeight="black"
                        color={ORANGE}
                        letterSpacing={-3.5}
                        lineHeight={0.94}
                        y={90 * (1 - w2)}
                        opacity={Math.min(w2 * 2, 1)}
                      >
                        VIDEO
                      </Text>
                    </Box>
                    <Box overflow="clip">
                      <Text
                        fontSize={86}
                        fontWeight="black"
                        color="#FFFFFF"
                        letterSpacing={-3.5}
                        lineHeight={0.94}
                        y={90 * (1 - w3)}
                        opacity={Math.min(w3 * 2, 1)}
                      >
                        FROM TSX.
                      </Text>
                    </Box>

                    <Box marginTop={22} opacity={subIn} y={14 * (1 - subIn)}>
                      <Text fontSize={22} fontWeight="medium" color={MUTED} lineHeight={1.35}>
                        One native binary. Zero dependencies.
                      </Text>
                    </Box>
                  </Column>

                  {/* Bottom hairline indicator */}
                  <Column gap={10}>
                    <Box width="100%" height={3} background="rgba(255,255,255,0.1)" radius={2}>
                      <Box width={barW} height={3} background={ORANGE} radius={2} />
                    </Box>
                    <Row width="100%">
                      <Text font="Menlo, SF Mono, monospace" fontSize={12} color={MUTED}>
                        MOEJS + MYGO RENDER
                      </Text>
                      <Spacer />
                      <Text font="Menlo, SF Mono, monospace" fontSize={12} color={MUTED}>
                        01 / 05
                      </Text>
                    </Row>
                  </Column>
                </Column>
              </Stack>
            )
          }}
        </Sequence>

        {/* ============================================================ */}
        {/* SCENE 2: ZERO DEPENDENCIES (2.5s - 5.2s | frames 150..312)   */}
        {/* ============================================================ */}
        <Sequence from={150} duration={162}>
          {(seq) => {
            const kickerIn = spring(seq, { duration: 0.35, bounce: 0.1 })
            const stampS = spring(seq.shift(96), { duration: 0.45, bounce: 0.25 })

            return (
              <Stack width="100%" height="100%" background={PAPER}>
                <Audio src={kick} volume={0.85} />
                <Audio src={tick} from={26} duration={10} volume={0.55} />
                <Audio src={tick} from={44} duration={10} volume={0.55} />
                <Audio src={tick} from={62} duration={10} volume={0.55} />
                <Audio src={tick} from={80} duration={10} volume={0.55} />
                <Audio src={kick} from={96} duration={20} volume={0.75} />

                <Column width="100%" height="100%" padding={[48, 48]} justify="between">
                  <Row width="100%" align="center" opacity={Math.min(kickerIn * 2, 1)}>
                    <Text
                      font="Menlo, SF Mono, monospace"
                      fontSize={14}
                      fontWeight="bold"
                      color={ORANGE}
                      letterSpacing={1.4}
                    >
                      LEAVE THE BLOAT BEHIND
                    </Text>
                    <Spacer />
                    <Text font="Menlo, SF Mono, monospace" fontSize={12} color="#71717A">
                      02 / 05
                    </Text>
                  </Row>

                  {/* 4 struck-out legacy dependencies */}
                  <Column gap={18} width="100%">
                    {droppedTools.map((tool, i) => {
                      const enter = spring(seq.shift(6 + i * 16), { duration: 0.35, bounce: 0.12 })
                      const slash = interpolate(seq.exact, [26 + i * 18, 38 + i * 18], [0, 1], {
                        easing: ease.out,
                      })
                      return (
                        <Stack
                          key={tool.name}
                          width="100%"
                          height={64}
                          align="center"
                          justify="start"
                          opacity={Math.min(enter * 2, 1)}
                          y={26 * (1 - enter)}
                        >
                          <Row width="100%" align="center" paddingY={4}>
                            <Text
                              fontSize={56}
                              fontWeight="black"
                              letterSpacing={-2}
                              color={slash > 0.5 ? "#A1A1AA" : INK}
                            >
                              {tool.name}
                            </Text>
                          </Row>
                          {/* Bold animated slash strike sized to the word */}
                          <Path
                            width={tool.slashW}
                            height={64}
                            d={`M 0 36 L ${tool.slashW} 30`}
                            stroke={ORANGE}
                            strokeWidth={7}
                            strokeCap="round"
                            trim={[0, slash]}
                          />
                        </Stack>
                      )
                    })}
                  </Column>

                  {/* Bottom punchline card */}
                  <Box
                    width="100%"
                    padding={[22, 24]}
                    radius={16}
                    background={INK}
                    y={36 * (1 - stampS)}
                    opacity={Math.min(stampS * 2, 1)}
                    scale={0.94 + 0.06 * stampS}
                  >
                    <Row width="100%" align="center">
                      <Column gap={4}>
                        <Text fontSize={28} fontWeight="black" color="#FFFFFF" letterSpacing={-0.8}>
                          Just one CLI binary.
                        </Text>
                        <Text font="Menlo, SF Mono, monospace" fontSize={14} color={MUTED}>
                          macOS · Linux · Windows
                        </Text>
                      </Column>
                      <Spacer />
                      <Box padding={[8, 16]} radius={10} background={ORANGE}>
                        <Text
                          font="Menlo, SF Mono, monospace"
                          fontSize={20}
                          fontWeight="bold"
                          color={INK}
                        >
                          mos
                        </Text>
                      </Box>
                    </Row>
                  </Box>
                </Column>
              </Stack>
            )
          }}
        </Sequence>

        {/* ============================================================ */}
        {/* SCENE 3: DX & CODE (5.2s - 8.6s | frames 312..516)           */}
        {/* ============================================================ */}
        <Sequence from={312} duration={204}>
          {(seq) => {
            const cardIn = spring(seq, { duration: 0.5, bounce: 0.16 })
            const termIn = spring(seq.shift(32), { duration: 0.45, bounce: 0.18 })
            const pct = interpolate(seq.exact, [50, 175], [0, 1], { easing: ease.inOut })
            const hlLine = Math.min(
              13,
              Math.max(5, Math.floor(interpolate(seq.exact, [20, 170], [5, 13]))),
            )
            const fpsReadout = Math.round(interpolate(pct, [0, 1], [148, 214]))

            return (
              <Stack width="100%" height="100%" background={CARBON}>
                <Audio src={kick} volume={0.8} />
                <Audio src={tick} from={175} duration={10} volume={0.65} />

                <Column width="100%" height="100%" padding={[44, 34]} justify="between">
                  {/* Header */}
                  <Column gap={8} paddingX={10}>
                    <Row width="100%" align="center">
                      <Text
                        font="Menlo, SF Mono, monospace"
                        fontSize={13}
                        fontWeight="bold"
                        color={ORANGE}
                        letterSpacing={1.4}
                      >
                        FAMILIAR TSX · INSTANT TYPES
                      </Text>
                      <Spacer />
                      <Text font="Menlo, SF Mono, monospace" fontSize={12} color={MUTED}>
                        03 / 05
                      </Text>
                    </Row>
                    <Text fontSize={40} fontWeight="black" color="#FFFFFF" letterSpacing={-1.5}>
                      Write UI. Export MP4.
                    </Text>
                  </Column>

                  {/* Code card */}
                  <Column
                    width="100%"
                    radius={18}
                    background="#121318"
                    border="1px solid rgba(255,255,255,0.1)"
                    overflow="clip"
                    y={32 * (1 - cardIn)}
                    opacity={Math.min(cardIn * 2, 1)}
                  >
                    <Row
                      width="100%"
                      padding={[11, 16]}
                      background="#181920"
                      align="center"
                      gap={8}
                    >
                      <Box width={10} height={10} radius={5} background="#FF5F56" />
                      <Box width={10} height={10} radius={5} background="#FFBD2E" />
                      <Box width={10} height={10} radius={5} background="#27C93F" />
                      <Spacer />
                      <Text font="Menlo, SF Mono, monospace" fontSize={12} color={MUTED}>
                        video.tsx
                      </Text>
                    </Row>
                    <Code
                      code={codeSample}
                      language="tsx"
                      fontSize={12.5}
                      background="#121318"
                      borderWidth={0}
                      radius={0}
                      padding={[14, 16]}
                      highlightLines={[hlLine, hlLine + 1]}
                    />
                  </Column>

                  {/* Live Terminal Render Card */}
                  <Column
                    width="100%"
                    padding={[18, 20]}
                    gap={12}
                    radius={16}
                    background="#14151A"
                    border="1px solid rgba(249, 115, 22, 0.32)"
                    y={28 * (1 - termIn)}
                    opacity={Math.min(termIn * 2, 1)}
                  >
                    <Row width="100%" align="center" gap={8}>
                      <Text font="Menlo, SF Mono, monospace" fontSize={15} fontWeight="bold" color={ORANGE}>
                        $
                      </Text>
                      <Text font="Menlo, SF Mono, monospace" fontSize={15} fontWeight="semibold" color="#FFFFFF">
                        mos render video.tsx
                      </Text>
                      <Spacer />
                      <Text
                        font="Menlo, SF Mono, monospace"
                        fontSize={13}
                        fontWeight="bold"
                        color={pct >= 0.99 ? "#4ADE80" : ORANGE}
                        fontFeatures="tnum"
                      >
                        {pct >= 0.99 ? "DONE" : `${Math.round(pct * 100)}%`}
                      </Text>
                    </Row>

                    <Box width="100%" height={8} radius={4} background="rgba(255,255,255,0.08)">
                      <Box
                        width={Math.max(8, pct * 430)}
                        height={8}
                        radius={4}
                        background={pct >= 0.99 ? "#4ADE80" : ORANGE}
                      />
                    </Box>

                    <Row width="100%" align="center">
                      <Text
                        font="Menlo, SF Mono, monospace"
                        fontSize={12}
                        color={MUTED}
                        fontFeatures="tnum"
                      >
                        {`${fpsReadout} fps · Metal GPU`}
                      </Text>
                      <Spacer />
                      <Text font="Menlo, SF Mono, monospace" fontSize={12} color="#E4E4E7">
                        out.mp4 (1080p)
                      </Text>
                    </Row>
                  </Column>
                </Column>
              </Stack>
            )
          }}
        </Sequence>

        {/* ============================================================ */}
        {/* SCENE 4: BLAZE ORANGE SPEED TAKEOVER (8.6s - 11.2s)          */}
        {/* ============================================================ */}
        <Sequence from={516} duration={156}>
          {(seq) => {
            const numS = spring(seq, { duration: 0.45, bounce: 0.22 })
            const countVal = interpolate(seq.exact, [0, 38], [4.2, 0.85], { easing: ease.out })
            const pills = ["METAL / D3D11 / VULKAN", "AUDIO MIXING", "HOT RELOAD PREVIEW"]

            return (
              <Stack width="100%" height="100%" background={ORANGE}>
                <Audio src={kick} volume={0.95} />

                <Column width="100%" height="100%" padding={[48, 44]} justify="between">
                  <Row width="100%" align="center">
                    <Text
                      font="Menlo, SF Mono, monospace"
                      fontSize={14}
                      fontWeight="bold"
                      color={INK}
                      letterSpacing={1.4}
                    >
                      NATIVE GPU SPEED
                    </Text>
                    <Spacer />
                    <Text font="Menlo, SF Mono, monospace" fontSize={12} fontWeight="bold" color={INK}>
                      04 / 05
                    </Text>
                  </Row>

                  <Column gap={8} scale={0.82 + 0.18 * numS} opacity={Math.min(numS * 2, 1)}>
                    <Text
                      fontSize={142}
                      fontWeight="black"
                      color={INK}
                      letterSpacing={-7}
                      lineHeight={0.9}
                      fontFeatures="tnum"
                    >
                      {`${countVal.toFixed(2)}s`}
                    </Text>
                    <Text fontSize={34} fontWeight="black" color={INK} letterSpacing={-1.2} lineHeight={1.1}>
                      to render 6 seconds of 1080p video + audio.
                    </Text>
                  </Column>

                  <Column gap={10} width="100%">
                    {pills.map((label, i) => {
                      const p = spring(seq.shift(18 + i * 10), { duration: 0.4, bounce: 0.18 })
                      return (
                        <Box
                          key={label}
                          width="100%"
                          padding={[13, 18]}
                          radius={12}
                          background={INK}
                          y={24 * (1 - p)}
                          opacity={Math.min(p * 2, 1)}
                        >
                          <Row width="100%" align="center">
                            <Text
                              font="Menlo, SF Mono, monospace"
                              fontSize={14}
                              fontWeight="bold"
                              color="#FFFFFF"
                              letterSpacing={0.6}
                            >
                              {label}
                            </Text>
                            <Spacer />
                            <Text font="Menlo, SF Mono, monospace" fontSize={14} fontWeight="bold" color={ORANGE}>
                              ✓
                            </Text>
                          </Row>
                        </Box>
                      )
                    })}
                  </Column>
                </Column>
              </Stack>
            )
          }}
        </Sequence>

        {/* ============================================================ */}
        {/* SCENE 5: CTA / OUTRO (11.2s - 14.0s | frames 672..840)       */}
        {/* ============================================================ */}
        <Sequence from={672}>
          {(seq) => {
            const heroS = spring(seq, { duration: 0.55, bounce: 0.24 })
            const cmdS = spring(seq.shift(18), { duration: 0.5, bounce: 0.16 })
            const linkIn = interpolate(seq.exact, [34, 54], [0, 1], { easing: ease.out })

            return (
              <Stack width="100%" height="100%" background={CARBON}>
                <Audio src={finaleChord} volume={0.8} />
                <Audio src={kick} volume={0.75} />

                <Column width="100%" height="100%" padding={[56, 44]} align="center" justify="center" gap={28}>
                  <SVG
                    src="../assets/icon.svg"
                    width={96}
                    height={96}
                    scale={0.65 + 0.35 * heroS}
                    opacity={Math.min(heroS * 2, 1)}
                  />

                  <Column align="center" gap={10} opacity={Math.min(heroS * 2, 1)} y={18 * (1 - heroS)}>
                    <Text fontSize={62} fontWeight="black" color="#FFFFFF" letterSpacing={-2.5}>
                      MotionScript
                    </Text>
                    <Text fontSize={20} color={MUTED} textAlign="center">
                      Single-binary video renderer in Go + TypeScript
                    </Text>
                  </Column>

                  {/* Install & run commands */}
                  <Column
                    width="100%"
                    padding={[20, 22]}
                    gap={12}
                    radius={16}
                    background="#14151A"
                    border="1px solid rgba(255,255,255,0.12)"
                    y={26 * (1 - cmdS)}
                    opacity={Math.min(cmdS * 2, 1)}
                  >
                    <Row gap={10} align="center">
                      <Text font="Menlo, SF Mono, monospace" fontSize={16} fontWeight="bold" color={ORANGE}>
                        $
                      </Text>
                      <Text font="Menlo, SF Mono, monospace" fontSize={16} fontWeight="semibold" color="#FFFFFF">
                        mos init my-video
                      </Text>
                    </Row>
                    <Row gap={10} align="center">
                      <Text font="Menlo, SF Mono, monospace" fontSize={16} fontWeight="bold" color={ORANGE}>
                        $
                      </Text>
                      <Text font="Menlo, SF Mono, monospace" fontSize={16} fontWeight="semibold" color="#FFFFFF">
                        mos preview video.tsx
                      </Text>
                    </Row>
                    <Row gap={10} align="center">
                      <Text font="Menlo, SF Mono, monospace" fontSize={16} fontWeight="bold" color={ORANGE}>
                        $
                      </Text>
                      <Text font="Menlo, SF Mono, monospace" fontSize={16} fontWeight="semibold" color="#FFFFFF">
                        mos render video.tsx
                      </Text>
                    </Row>
                  </Column>

                  {/* GitHub CTA pill */}
                  <Box
                    padding={[12, 24]}
                    radius={999}
                    background={ORANGE}
                    opacity={linkIn}
                    y={14 * (1 - linkIn)}
                  >
                    <Text
                      font="Menlo, SF Mono, monospace"
                      fontSize={16}
                      fontWeight="bold"
                      color={INK}
                    >
                      github.com/egoist/motionscript
                    </Text>
                  </Box>
                </Column>
              </Stack>
            )
          }}
        </Sequence>
      </Stack>
    )
  },
})
