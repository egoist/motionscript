package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/render"
)

func parseCodec(raw string) (render.Codec, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return render.DefaultCodec, nil
	case "h264", "avc", "x264":
		return render.H264, nil
	case "hevc", "h265", "x265":
		return render.HEVC, nil
	case "prores", "prores422":
		return render.ProRes, nil
	case "prores4444":
		return render.ProRes4444, nil
	case "vp9":
		return render.VP9, nil
	default:
		return render.DefaultCodec, fmt.Errorf("unknown codec %q (expected h264, hevc, prores, prores4444, or vp9)", raw)
	}
}

func parseRenderer(raw string) (render.Renderer, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return render.Auto, nil
	case "gpu":
		return render.GPU, nil
	case "cpu":
		return render.CPU, nil
	default:
		return render.Auto, fmt.Errorf("unknown renderer %q (expected auto, gpu, or cpu)", raw)
	}
}

func parseEncoder(raw string) (render.Encoder, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "system", "native":
		return render.System, nil
	case "ffmpeg":
		return render.FFmpeg, nil
	default:
		return render.System, fmt.Errorf("unknown encoder %q (expected system or ffmpeg)", raw)
	}
}

// parseBitrate parses integer bps or suffixed strings like "8M", "5000k", "192k".
func parseBitrate(raw string) (int, error) {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return 0, nil
	}
	mult := 1.0
	switch {
	case strings.HasSuffix(s, "mbps"):
		mult = 1_000_000
		s = strings.TrimSuffix(s, "mbps")
	case strings.HasSuffix(s, "kbps"):
		mult = 1_000
		s = strings.TrimSuffix(s, "kbps")
	case strings.HasSuffix(s, "m"):
		mult = 1_000_000
		s = strings.TrimSuffix(s, "m")
	case strings.HasSuffix(s, "k"):
		mult = 1_000
		s = strings.TrimSuffix(s, "k")
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("invalid bitrate %q (examples: 8M, 5000k, 192k)", raw)
	}
	return int(v * mult), nil
}

// loadPropsArg parses either inline JSON (`{"title":"Hi"}`) or `@path/to/props.json`.
func loadPropsArg(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if strings.HasPrefix(raw, "@") {
		p := strings.TrimSpace(raw[1:])
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("read props file %q: %w", p, err)
		}
		return data, nil
	}
	return []byte(raw), nil
}
