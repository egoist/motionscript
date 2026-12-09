import {
  Audio,
  Badge,
  Box,
  Button,
  Column,
  Path,
  PrimaryButton,
  ProgressBar,
  Row,
  Sequence,
  Slider,
  Spacer,
  Stack,
  Switch,
  Text,
  defineVideo,
  ease,
  interpolate,
  linearGradient,
  radialGradient,
  spring,
  synthSound,
} from "motionscript"

// Synthesized chime sound — zero external audio files needed.
const pluck = synthSound(0.55, (t) => {
  const env = Math.exp(-7 * t) * Math.min(t / 0.004, 1)
  return 0.28 * env * (Math.sin(2 * Math.PI * 440 * t) + 0.4 * Math.sin(2 * Math.PI * 880 * t))
})

const bgGlow = radialGradient({
  stops: [
    ["rgba(34, 211, 238, 0.22)", 0],
    ["rgba(168, 85, 247, 0.12)", 0.45],
    ["rgba(11, 17, 32, 0)", 1],
  ],
  center: [0.5, 0.42],
})

const pillGrad = linearGradient({
  from: "#22d3ee",
  to: "#818cf8",
  angle: 135,
  oklab: true,
})

const renderers = ["Metal", "Direct3D 11", "Vulkan", "CPU"]

export default defineVideo({
  width: 1920,
  height: 1080,
  fps: 30,
  duration: "6s",
  scale: 2,
  background: "#0b1120",
  defaultProps: {
    brand: "MotionScript",
    tagline: "Programmatic video in TypeScript — rendered natively on GPU",
  },
  render(frame, props) {
    return (
      <Stack width="100%" height="100%">
        <Box width="100%" height="100%" background={bgGlow} />

        {/* Scene 1: Hero Title */}
        <Sequence from={0} duration={72}>
          {(seq) => {
            const hero = spring(seq, "bouncy")
            const sub = seq.shift(10)
            const out = interpolate(seq.exact, [56, 71], [1, 0], { easing: ease.inOut })
            const waveReveal = interpolate(seq.exact, [8, 42], [0, 1], { easing: ease.out })
            return (
              <Column width="100%" height="100%" align="center" justify="center" gap={16} opacity={out}>
                <Audio src={pluck} volume={0.7} />
                <Box
                  padding={[6, 16]}
                  radius={999}
                  background={pillGrad}
                  opacity={Math.min(hero * 1.6, 1)}
                  y={-18 * (1 - hero)}
                >
                  <Text fontSize={13} fontWeight="bold" color="#020617" letterSpacing={1.4}>
                    ZERO DEPENDENCIES · SINGLE BINARY
                  </Text>
                </Box>

                <Text
                  fontSize={108}
                  fontWeight="bold"
                  letterSpacing={-3}
                  color="#f8fafc"
                  scale={0.68 + 0.32 * hero}
                  opacity={Math.min(hero * 1.5, 1)}
                >
                  {props.brand}
                </Text>

                <Text
                  fontSize={24}
                  color="#94a3b8"
                  opacity={interpolate(sub.exact, [0, 14], [0, 1])}
                  y={interpolate(sub.exact, [0, 14], [20, 0], { easing: ease.out })}
                >
                  {props.tagline}
                </Text>

                {/* Animated SVG stroke reveal */}
                <Path
                  width={260}
                  height={28}
                  d="M 10 14 Q 70 2, 130 14 T 250 14"
                  stroke={pillGrad}
                  strokeWidth={3.5}
                  strokeCap="round"
                  trim={[0, waveReveal]}
                />
              </Column>
            )
          }}
        </Sequence>

        {/* Scene 2: Native UI Showcase Card */}
        <Sequence from={58} duration={74}>
          {(seq) => {
            const rise = spring(seq, "snappy")
            const out = interpolate(seq.exact, [58, 73], [1, 0], { easing: ease.inOut })
            const quality = interpolate(seq.exact, [8, 48], [0.15, 0.92], { easing: ease.inOut })
            const progress = interpolate(seq.exact, [16, 66], [0, 1])
            const enabled = seq.index >= 26
            return (
              <Column width="100%" height="100%" align="center" justify="center" opacity={out}>
                <Audio src={pluck} volume={0.6} />
                <Column
                  width={460}
                  padding={28}
                  gap={18}
                  radius={24}
                  background="#111827"
                  border="1px solid #1f2937"
                  shadow={{ y: 24, blur: 60, color: "rgba(0, 0, 0, 0.55)" }}
                  y={72 * (1 - rise)}
                  opacity={Math.min(rise * 2, 1)}
                >
                  <Row align="center" width="100%">
                    <Text fontSize={24} fontWeight="bold" color="#f8fafc">
                      Export Video
                    </Text>
                    <Spacer />
                    <Switch checked={enabled} label="Hardware GPU" />
                  </Row>

                  <Text fontSize={14} color="#94a3b8" fontFeatures="tnum">
                    {`Quality ${Math.round(quality * 100)}%`}
                  </Text>
                  <Slider value={quality} min={0} max={1} />
                  <ProgressBar value={progress} />

                  <Row gap={10} width="100%" align="center">
                    <Badge label={`frame ${seq.index}`} />
                    <Spacer />
                    <Button label="Cancel" />
                    <PrimaryButton label="Render" />
                  </Row>
                </Column>
              </Column>
            )
          }}
        </Sequence>

        {/* Scene 3: GPU Backends Outro */}
        <Sequence from={120}>
          {(seq) => {
            const titleIn = interpolate(seq.exact, [0, 14], [0, 1], { easing: ease.out })
            const out = interpolate(seq.exact, [seq.count - 14, seq.count - 1], [1, 0])
            return (
              <Column width="100%" height="100%" align="center" justify="center" gap={24} opacity={out}>
                <Audio src={pluck} volume={0.75} />
                <Text
                  fontSize={54}
                  fontWeight="bold"
                  color="#f8fafc"
                  opacity={titleIn}
                  y={16 * (1 - titleIn)}
                >
                  Drawn on the GPU
                </Text>

                <Row gap={14}>
                  {renderers.map((name, i) => {
                    const chipIn = spring(seq.shift(8 + i * 5), "snappy")
                    return (
                      <Box
                        key={name}
                        padding={[10, 20]}
                        radius={14}
                        background="rgba(34, 211, 238, 0.12)"
                        border="1px solid rgba(34, 211, 238, 0.25)"
                        opacity={Math.min(chipIn * 2, 1)}
                        y={28 * (1 - chipIn)}
                      >
                        <Text fontSize={22} fontWeight="semibold" color="#22d3ee">
                          {name}
                        </Text>
                      </Box>
                    )
                  })}
                </Row>
              </Column>
            )
          }}
        </Sequence>
      </Stack>
    )
  },
})
