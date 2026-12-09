package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/egoist/motionscript/internal/types"
)

const starterVideoTSX = `import {
  Audio,
  Box,
  Column,
  Row,
  Sequence,
  Stack,
  Text,
  defineVideo,
  ease,
  interpolate,
  linearGradient,
  radialGradient,
  spring,
  synthSound,
} from "motionscript"

// Procedural pluck sound — zero external audio files required!
const chime = synthSound(0.55, (t) => {
  const env = Math.exp(-7 * t) * Math.min(t / 0.004, 1)
  return 0.25 * env * (Math.sin(2 * Math.PI * 523.25 * t) + 0.45 * Math.sin(2 * Math.PI * 1046.5 * t))
})

const bgGlow = radialGradient({
  stops: [
    ["rgba(56, 189, 248, 0.22)", 0],
    ["rgba(139, 92, 246, 0.12)", 0.45],
    ["rgba(2, 6, 23, 0)", 1],
  ],
  center: [0.5, 0.45],
})

const accentGrad = linearGradient({
  from: "#38bdf8",
  to: "#a855f7",
  angle: 135,
  oklab: true,
})

const badges = ["Zero Deps", "Native GPU", "TSX & TS", "Audio Mixing"]

export default defineVideo({
  width: 1920,
  height: 1080,
  fps: 30,
  duration: "5s",
  scale: 2,
  background: "#020617",
  defaultProps: {
    title: "MotionScript",
    subtitle: "Write videos in TypeScript. Render natively on GPU.",
  },
  render(frame, props) {
    const intro = spring(frame, { duration: 0.65, bounce: 0.24 })
    const fadeOut = interpolate(frame.exact, [frame.count - 20, frame.count - 1], [1, 0], {
      easing: ease.inOut,
    })

    return (
      <Stack width="100%" height="100%" opacity={fadeOut}>
        {/* Ambient radial glow */}
        <Box width="100%" height="100%" background={bgGlow} />

        {/* Scene 1: Hero Title */}
        <Sequence from={0} duration={frame.count}>
          <Audio src={chime} volume={0.75} />
          <Column width="100%" height="100%" align="center" justify="center" gap={18}>
            <Box
              padding={[6, 16]}
              radius={999}
              background={accentGrad}
              opacity={Math.min(intro * 1.6, 1)}
              y={interpolate(intro, [0, 1], [-18, 0])}
            >
              <Text fontSize={14} fontWeight="semibold" color="#020617" letterSpacing={1.2}>
                MOEJS + MYGO RENDER
              </Text>
            </Box>

            <Text
              fontSize={92}
              fontWeight="bold"
              letterSpacing={-3}
              color="#f8fafc"
              scale={0.82 + 0.18 * intro}
              opacity={Math.min(intro * 1.5, 1)}
            >
              {props.title}
            </Text>

            {(() => {
              const sub = frame.shift(14)
              const subIn = interpolate(sub.exact, [0, 18], [0, 1], { easing: ease.out })
              return (
                <Column align="center" gap={24}>
                  <Text
                    fontSize={24}
                    color="#94a3b8"
                    opacity={subIn}
                    y={interpolate(subIn, [0, 1], [16, 0])}
                  >
                    {props.subtitle}
                  </Text>

                  <Row gap={12}>
                    {badges.map((label, i) => {
                      const s = spring(sub.shift(8 + i * 5), "snappy")
                      return (
                        <Box
                          key={label}
                          padding={[8, 16]}
                          radius={12}
                          background="rgba(15, 23, 42, 0.85)"
                          border="1px solid rgba(148, 163, 184, 0.2)"
                          opacity={Math.min(s * 1.8, 1)}
                          y={24 * (1 - s)}
                          scale={0.9 + 0.1 * s}
                        >
                          <Text fontSize={15} fontWeight="medium" color="#e2e8f0">
                            {label}
                          </Text>
                        </Box>
                      )
                    })}
                  </Row>
                </Column>
              )
            })()}
          </Column>
        </Sequence>
      </Stack>
    )
  },
})
`

const starterTSConfig = `{
  "compilerOptions": {
    "target": "ESNext",
    "module": "ESNext",
    "moduleResolution": "Bundler",
    "jsx": "react-jsx",
    "jsxImportSource": "motionscript",
    "strict": true,
    "noEmit": true,
    "baseUrl": ".",
    "paths": {
      "motionscript": ["./.motionscript/motionscript.d.ts"],
      "motionscript/*": ["./.motionscript/*.d.ts"]
    }
  },
  "include": ["**/*.ts", "**/*.tsx", ".motionscript/**/*.d.ts"]
}
`

func runInit(args []string) error {
	dir := "."
	if len(args) > 0 && args[0] != "" {
		dir = args[0]
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return err
	}

	typesDir, err := types.WriteToDir(absDir)
	if err != nil {
		return err
	}

	videoPath := filepath.Join(absDir, "video.tsx")
	if _, err := os.Stat(videoPath); os.IsNotExist(err) {
		if err := os.WriteFile(videoPath, []byte(starterVideoTSX), 0o644); err != nil {
			return err
		}
		fmt.Printf("  created %s\n", videoPath)
	} else {
		fmt.Printf("  exists  %s (kept)\n", videoPath)
	}

	tsconfigPath := filepath.Join(absDir, "tsconfig.json")
	if _, err := os.Stat(tsconfigPath); os.IsNotExist(err) {
		if err := os.WriteFile(tsconfigPath, []byte(starterTSConfig), 0o644); err != nil {
			return err
		}
		fmt.Printf("  created %s\n", tsconfigPath)
	} else {
		fmt.Printf("  exists  %s (kept)\n", tsconfigPath)
	}

	fmt.Printf("  updated %s\n\n", typesDir)
	fmt.Println("Next steps:")
	if dir != "." {
		fmt.Printf("  cd %s\n", dir)
	}
	fmt.Println("  mos preview video.tsx     # live native preview with hot reload")
	fmt.Println("  mos render video.tsx      # render to video.mp4 on GPU")
	return nil
}

func runTypes(args []string) error {
	dir := "."
	if len(args) > 0 && args[0] != "" {
		dir = args[0]
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	outDir, err := types.WriteToDir(absDir)
	if err != nil {
		return err
	}
	fmt.Printf("Wrote TypeScript definitions to %s\n", outDir)
	return nil
}
