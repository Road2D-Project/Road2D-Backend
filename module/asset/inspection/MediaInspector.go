package inspection

import (
	"Road-To-Destination-BE/module/asset/service"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	_ "golang.org/x/image/webp"
)

// Decoder limits are independent of compressed byte limits: a small compressed
// image can otherwise request a very large allocation.
const maxImagePixels int64 = 50000000

type MediaInspector struct{ probePath string }

func NewMediaInspector() *MediaInspector {
	path := strings.TrimSpace(os.Getenv("FFPROBE_PATH"))
	if path == "" {
		path = "ffprobe"
	}
	return &MediaInspector{path}
}
func (i *MediaInspector) CheckAvailable(contentType string) error {
	if strings.HasPrefix(contentType, "image/") {
		return nil
	}
	if _, err := exec.LookPath(i.probePath); err != nil {
		return service.ErrInspectorUnavailable
	}
	return nil
}
func (i *MediaInspector) InspectFile(ctx context.Context, path, contentType string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if strings.HasPrefix(contentType, "image/") {
		return inspectImage(path, contentType)
	}
	if err := i.CheckAvailable(contentType); err != nil {
		return err
	}
	work, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	// Validate geometry/codec before a full frame decode can allocate buffers.
	header, err := i.runProbe(work, path, false)
	if err != nil {
		return err
	}
	if err := validateProbeMetadata(header, contentType, false); err != nil {
		return err
	}
	decoded, err := i.runProbe(work, path, true)
	if err != nil {
		return err
	}
	return validateProbe(decoded, contentType)
}
func (i *MediaInspector) runProbe(ctx context.Context, path string, decode bool) ([]byte, error) {
	output := &boundedBuffer{limit: 8 * 1024 * 1024}
	stderr := &boundedBuffer{limit: 4096}
	entries := "format=format_name,duration:stream=codec_name,codec_type,width,height,duration,nb_read_frames"
	args := []string{"-v", "error", "-max_alloc", "67108864", "-protocol_whitelist", "file,pipe", "-format_whitelist", "mov,mp4,m4a,3gp,3g2,mj2,matroska,webm,mp3,aac,ogg,wav", "-probesize", "25000000", "-analyzeduration", "10000000"}
	if decode {
		args = append(args, "-count_frames", "-show_frames")
		entries += ":frame=best_effort_timestamp_time,duration_time,pkt_duration_time"
	}
	args = append(args, "-show_entries", entries, "-of", "json", path)
	command := exec.CommandContext(ctx, i.probePath, args...)
	command.Stdout, command.Stderr = output, stderr
	err := command.Run()
	if err != nil || stderr.Len() > 0 || ctx.Err() != nil {
		return nil, service.ErrInvalidMedia
	}
	return output.Bytes(), nil
}
func inspectImage(path, contentType string) error {
	expected := map[string]string{"image/png": "png", "image/jpeg": "jpeg", "image/webp": "webp"}[contentType]
	if expected == "" {
		return service.ErrInvalidMedia
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	config, format, err := image.DecodeConfig(file)
	if err != nil || format != expected || config.Width < 1 || config.Height < 1 || config.Width > 8192 || config.Height > 8192 || int64(config.Width)*int64(config.Height) > maxImagePixels {
		return service.ErrInvalidMedia
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	decoded, format, err := image.Decode(file)
	if err != nil || format != expected || decoded.Bounds().Dx() != config.Width || decoded.Bounds().Dy() != config.Height {
		return service.ErrInvalidMedia
	}
	return nil
}

type probeData struct {
	Frames []struct {
		Timestamp      string `json:"best_effort_timestamp_time"`
		Duration       string `json:"duration_time"`
		PacketDuration string `json:"pkt_duration_time"`
	} `json:"frames"`
	Format struct {
		FormatName string `json:"format_name"`
		Duration   string `json:"duration"`
	} `json:"format"`
	Streams []struct {
		CodecName string `json:"codec_name"`
		CodecType string `json:"codec_type"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
		Duration  string `json:"duration"`
		Frames    string `json:"nb_read_frames"`
	} `json:"streams"`
}

func parseDuration(value string) float64 {
	n, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return 0
	}
	return n
}
func contains(list, value string) bool {
	for _, part := range strings.Split(list, ",") {
		if part == value {
			return true
		}
	}
	return false
}
func validateProbe(data []byte, contentType string) error {
	if err := validateProbeMetadata(data, contentType, true); err != nil {
		return err
	}
	var probe probeData
	if json.Unmarshal(data, &probe) != nil || len(probe.Frames) == 0 {
		return service.ErrInvalidMedia
	}
	minimum, maximum := math.Inf(1), math.Inf(-1)
	for _, frame := range probe.Frames {
		at, err := strconv.ParseFloat(frame.Timestamp, 64)
		if err != nil || math.IsNaN(at) || math.IsInf(at, 0) {
			return service.ErrInvalidMedia
		}
		length := parseDuration(frame.Duration)
		if length == 0 {
			length = parseDuration(frame.PacketDuration)
		}
		minimum = math.Min(minimum, at)
		maximum = math.Max(maximum, at+length)
	}
	limit := float64(300)
	if strings.HasPrefix(contentType, "video/") {
		limit = 60
	}
	if maximum-minimum > limit+0.05 {
		return service.ErrInvalidMedia
	}
	return nil
}
func validateProbeMetadata(data []byte, contentType string, requireFrames bool) error {
	var probe probeData
	if json.Unmarshal(data, &probe) != nil || len(probe.Streams) == 0 || len(probe.Streams) > 2 {
		return service.ErrInvalidMedia
	}
	container, codecs, maxDuration := "", "", float64(300)
	switch contentType {
	case "video/mp4":
		container, codecs, maxDuration = "mp4", "h264", 60
	case "video/webm":
		container, codecs, maxDuration = "webm", "vp8,vp9,av1", 60
	case "audio/mpeg":
		container, codecs = "mp3", "mp3"
	case "audio/mp4":
		container, codecs = "mp4", "aac"
	case "audio/aac":
		container, codecs = "aac", "aac"
	case "audio/ogg":
		container, codecs = "ogg", "opus,vorbis"
	case "audio/webm":
		container, codecs = "webm", "opus,vorbis"
	case "audio/wav":
		container, codecs = "wav", "pcm_s16le,pcm_s24le,pcm_s32le,pcm_f32le,pcm_u8"
	default:
		return service.ErrInvalidMedia
	}
	if !contains(probe.Format.FormatName, container) {
		return service.ErrInvalidMedia
	}
	length := parseDuration(probe.Format.Duration)
	videos, audios := 0, 0
	for _, stream := range probe.Streams {
		frames, _ := strconv.ParseInt(stream.Frames, 10, 64)
		if requireFrames && frames <= 0 {
			return service.ErrInvalidMedia
		}
		if n := parseDuration(stream.Duration); n > length {
			length = n
		}
		switch stream.CodecType {
		case "video":
			videos++
			if !strings.HasPrefix(contentType, "video/") || !contains(codecs, stream.CodecName) || stream.Width < 1 || stream.Height < 1 || stream.Width > 4096 || stream.Height > 4096 || int64(stream.Width)*int64(stream.Height) > 8294400 {
				return service.ErrInvalidMedia
			}
		case "audio":
			audios++
			allowed := codecs
			if strings.HasPrefix(contentType, "video/") {
				allowed = "aac"
				if container == "webm" {
					allowed = "opus,vorbis"
				}
			}
			if !contains(allowed, stream.CodecName) {
				return service.ErrInvalidMedia
			}
		default:
			return service.ErrInvalidMedia
		}
	}
	if length <= 0 || length > maxDuration || videos > 1 || audios > 1 {
		return service.ErrInvalidMedia
	}
	if strings.HasPrefix(contentType, "video/") && videos != 1 {
		return service.ErrInvalidMedia
	}
	if strings.HasPrefix(contentType, "audio/") && (audios != 1 || videos != 0) {
		return service.ErrInvalidMedia
	}
	return nil
}

type boundedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, errors.New("probe output limit exceeded")
	}
	return b.Buffer.Write(p)
}
