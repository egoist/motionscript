import {
  Box,
  Canvas,
  Code,
  Column,
  Row,
  Stack,
  Text,
  defineVideo,
  ease,
  interpolate,
  linearGradient,
  spring,
} from "motionscript"

const snippet = `import { defineVideo, Column, Text, spring } from "motionscript"

export default defineVideo({
  width: 1920,
  height: 1080,
  fps: 60,
  duration: "5s",
  render(frame) {
    const s = spring(frame, "bouncy")
    return (
      <Column width="100%" height="100%" align="center" justify="center">
        <Text fontSize={96} scale={0.7 + 0.3 * s}>Hello GPU!</Text>
      </Column>
    )
  },
})`

const bg = linearGradient({
  from: "#0f172a",
  to: "#1e1b4b",
  angle: 145,
  oklab: true,
})

export default defineVideo({
  width: 1920,
  height: 1080,
  fps: 30,
  duration: "4s",
  scale: 2,
  background: "#0f172a",
  render(frame) {
    const cardIn = spring(frame, { duration: 0.6, bounce: 0.18 })
    const activeLine = Math.min(16, Math.max(1, Math.floor(interpolate(frame.exact, [20, 100], [3, 13]))))

    return (
      <Stack width="100%" height="100%" background={bg}>
        {/* Animated background rings via 2D Canvas */}
        <Canvas
          width="100%"
          height="100%"
          draw={(ctx, w, h) => {
            for (let i = 0; i < 4; i++) {
              const r = 160 + i * 95 + Math.sin(frame.seconds * 1.8 + i) * 14
              ctx.circle(w * 0.5, h * 0.5, r, null, "rgba(129, 140, 248, 0.10)", 1.5)
            }
          }}
        />

        <Column width="100%" height="100%" align="center" justify="center" gap={20}>
          <Row
            gap={8}
            align="center"
            opacity={interpolate(frame.exact, [0, 15], [0, 1], { easing: ease.out })}
          >
            <Text fontSize={26} fontWeight="bold" color="#f8fafc">
              Syntax-Highlighted Code Blocks
            </Text>
          </Row>

          <Box
            radius={18}
            shadow={{ y: 28, blur: 70, color: "rgba(0, 0, 0, 0.6)" }}
            scale={0.92 + 0.08 * cardIn}
            opacity={Math.min(cardIn * 1.8, 1)}
            y={30 * (1 - cardIn)}
          >
            <Code
              code={snippet}
              language="tsx"
              fontSize={16}
              lineNumbers
              highlightLines={[activeLine, activeLine + 1]}
            />
          </Box>
        </Column>
      </Stack>
    )
  },
})
