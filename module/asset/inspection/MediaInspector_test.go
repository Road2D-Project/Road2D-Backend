package inspection

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"Road-To-Destination-BE/module/asset/service"
)

func TestInspectImageAccepts48MPPhonePhotoAndRejectsOver50MP(t *testing.T) {
	path := filepath.Join(t.TempDir(), "phone.jpg")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(file, image.NewGray(image.Rect(0, 0, 8064, 6048)), nil); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := NewMediaInspector().InspectFile(t.Context(), path, "image/jpeg"); err != nil {
		t.Fatalf("48 MP photo rejected: %v", err)
	}

	// Keep each dimension legal while exceeding the total pixel budget.
	path = filepath.Join(t.TempDir(), "large.png")
	file, err = os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		file.Close()
		t.Fatal(err)
	}
	file.Close()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	binary.BigEndian.PutUint32(data[16:20], 8192)
	binary.BigEndian.PutUint32(data[20:24], 8192)
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := NewMediaInspector().InspectFile(t.Context(), path, "image/png"); !errors.Is(err, service.ErrInvalidMedia) {
		t.Fatalf("over 50 MP: %v", err)
	}
}

func TestInspectImageDecodesBytesAndRejectsSpoofedOrTruncatedFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "photo.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	file.Close()
	inspector := NewMediaInspector()
	if err := inspector.InspectFile(context.Background(), path, "image/png"); err != nil {
		t.Fatal(err)
	}
	if err := inspector.InspectFile(t.Context(), path, "image/jpeg"); !errors.Is(err, service.ErrInvalidMedia) {
		t.Fatalf("spoofed type: %v", err)
	}
	data, _ := os.ReadFile(path)
	if err := os.WriteFile(path, data[:40], 0600); err != nil {
		t.Fatal(err)
	}
	if err := inspector.InspectFile(t.Context(), path, "image/png"); !errors.Is(err, service.ErrInvalidMedia) {
		t.Fatalf("truncated: %v", err)
	}
	// A valid IHDR checksum with excessive geometry must fail before full decode.
	binary.BigEndian.PutUint32(data[16:20], 8193)
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := inspector.InspectFile(t.Context(), path, "image/png"); !errors.Is(err, service.ErrInvalidMedia) {
		t.Fatalf("geometry: %v", err)
	}
}

func TestProbeRejectsUnsupportedCodecsAndDecodedDurationBypass(t *testing.T) {
	const valid = `{"format":{"format_name":"mov,mp4,m4a,3gp,3g2,mj2","duration":"1"},"streams":[{"codec_type":"video","codec_name":"h264","width":640,"height":480,"nb_read_frames":"2"}],"frames":[{"best_effort_timestamp_time":"0","duration_time":"0.04"},{"best_effort_timestamp_time":"0.96","duration_time":"0.04"}]}`
	if err := validateProbe([]byte(valid), "video/mp4"); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"codec", "geometry", "duration", "timestamp", "frames", "extra_stream"} {
		t.Run(scenario, func(t *testing.T) {
			var data map[string]any
			json.Unmarshal([]byte(valid), &data)
			stream := data["streams"].([]any)[0].(map[string]any)
			switch scenario {
			case "codec":
				stream["codec_name"] = "hevc"
			case "geometry":
				stream["width"] = 10000
			case "duration":
				data["frames"].([]any)[1].(map[string]any)["best_effort_timestamp_time"] = "65"
			case "timestamp":
				data["frames"].([]any)[0].(map[string]any)["best_effort_timestamp_time"] = "NaN"
			case "frames":
				stream["nb_read_frames"] = "0"
			case "extra_stream":
				data["streams"] = append(data["streams"].([]any), map[string]any{"codec_type": "subtitle", "nb_read_frames": "1"})
			}
			raw, _ := json.Marshal(data)
			if err := validateProbe(raw, "video/mp4"); !errors.Is(err, service.ErrInvalidMedia) {
				t.Fatalf("accepted %s: %v", scenario, err)
			}
		})
	}
}

func TestMissingProbeIsRetryableRatherThanInvalidMedia(t *testing.T) {
	inspector := &MediaInspector{probePath: filepath.Join(t.TempDir(), "missing-ffprobe")}
	if err := inspector.CheckAvailable("audio/mpeg"); !errors.Is(err, service.ErrInspectorUnavailable) {
		t.Fatal(err)
	}
	if err := inspector.CheckAvailable("image/png"); err != nil {
		t.Fatal(err)
	}
}

func TestInspectWAVWithInstalledProbe(t *testing.T) {
	inspector := NewMediaInspector()
	if err := inspector.CheckAvailable("audio/wav"); err != nil {
		t.Skip("ffprobe not installed; parser/worker tests still run")
	}
	for _, seconds := range []int{1, 301} {
		data := make([]byte, 44+seconds*8000*2)
		copy(data[0:4], "RIFF")
		binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)-8))
		copy(data[8:16], "WAVEfmt ")
		binary.LittleEndian.PutUint32(data[16:20], 16)
		binary.LittleEndian.PutUint16(data[20:22], 1)
		binary.LittleEndian.PutUint16(data[22:24], 1)
		binary.LittleEndian.PutUint32(data[24:28], 8000)
		binary.LittleEndian.PutUint32(data[28:32], 16000)
		binary.LittleEndian.PutUint16(data[32:34], 2)
		binary.LittleEndian.PutUint16(data[34:36], 16)
		copy(data[36:40], "data")
		binary.LittleEndian.PutUint32(data[40:44], uint32(len(data)-44))
		path := filepath.Join(t.TempDir(), "sample.wav")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		err := inspector.InspectFile(t.Context(), path, "audio/wav")
		if seconds == 1 && err != nil {
			t.Fatalf("valid PCM WAV: %v", err)
		}
		if seconds > 300 && !errors.Is(err, service.ErrInvalidMedia) {
			t.Fatalf("long audio: %v", err)
		}
	}
}

func TestInspectMP4WithInstalledEncoderAndProbe(t *testing.T) {
	inspector := NewMediaInspector()
	encoder, err := exec.LookPath("ffmpeg")
	if err != nil || inspector.CheckAvailable("video/mp4") != nil {
		t.Skip("ffmpeg/ffprobe not installed")
	}
	path := filepath.Join(t.TempDir(), "sample.mp4")
	command := exec.CommandContext(t.Context(), encoder, "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=16x16:d=0.2", "-an", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-y", path)
	if data, err := command.CombinedOutput(); err != nil {
		t.Fatalf("encode test video: %v %s", err, data)
	}
	if err := inspector.InspectFile(t.Context(), path, "video/mp4"); err != nil {
		t.Fatalf("valid H.264 MP4: %v", err)
	}
}
