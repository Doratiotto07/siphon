package hwaccel

import "testing"

func TestNormalizePref(t *testing.T) {
	cases := map[string]string{
		"":           PrefAuto,
		"auto":       PrefAuto,
		"NVIDIA":     PrefNVENC,
		"h264_nvenc": PrefNVENC,
		"intel":      PrefQSV,
		"h264_qsv":   PrefQSV,
		"AMD":        PrefAMF,
		"h264_amf":   PrefAMF,
		"cpu":        PrefCPU,
		"libx264":    PrefCPU,
		"unknown":    PrefAuto,
	}
	for in, want := range cases {
		if got := NormalizePref(in); got != want {
			t.Fatalf("NormalizePref(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDetectReturnsAllFourEncoders(t *testing.T) {
	caps := Detect("ffmpeg", true)
	if len(caps.Encoders) != 4 {
		t.Fatalf("expected 4 encoders, got %d", len(caps.Encoders))
	}
	if caps.Recommended == "" {
		t.Fatal("expected non-empty recommended encoder")
	}
	resolved, args := VideoCodecArgs("ffmpeg", PrefAuto)
	if resolved == "" || len(args) == 0 {
		t.Fatalf("unexpected resolved args: %q %v", resolved, args)
	}
}
