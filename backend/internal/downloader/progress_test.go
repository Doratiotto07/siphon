package downloader

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestParseProgressLine(t *testing.T) {
	upd, ok := ParseProgressLine("BVD_PROG: 42.5%| 3.20MiB/s|00:12|downloading")
	if !ok {
		t.Fatal("expected progress line to match")
	}
	if upd.Stage != StageDownloading || upd.Percent != 42.5 || upd.Speed != "3.20MiB/s" || upd.ETA != "00:12" {
		t.Fatalf("unexpected update: %+v", upd)
	}

	fin, ok := ParseProgressLine("BVD_PROG:100.0%|NA|NA|finished")
	if !ok || fin.Stage != StageMerging || fin.Percent != 99 || fin.Speed != "" || fin.ETA != "" {
		t.Fatalf("unexpected finished update: %+v (ok=%v)", fin, ok)
	}

	merge, ok := ParseProgressLine("[Merger] Merging formats into \"output.mp4\"")
	if !ok || merge.Stage != StageMerging {
		t.Fatalf("expected merge stage, got %+v (ok=%v)", merge, ok)
	}

	if _, ok := ParseProgressLine("random noise line"); ok {
		t.Fatal("expected noise line to be ignored")
	}
}

func TestNormalizeQualityAndFormatArgs(t *testing.T) {
	if got := NormalizeQuality("1080"); got != "1080" {
		t.Fatalf("expected 1080, got %q", got)
	}
	if got := NormalizeQuality("audio"); got != "audio-m4a" {
		t.Fatalf("expected audio-m4a, got %q", got)
	}
	if got := NormalizeQuality("audio-wav"); got != "audio-wav" {
		t.Fatalf("expected audio-wav, got %q", got)
	}
	if got := NormalizeQuality("flac"); got != "audio-flac" {
		t.Fatalf("expected audio-flac, got %q", got)
	}
	if got := NormalizeQuality("999;rm -rf /"); got != "best" {
		t.Fatalf("expected malicious quality to fallback to best, got %q", got)
	}
	if got := NormalizeAudioBitrate("192 kbps"); got != "192" {
		t.Fatalf("expected 192, got %q", got)
	}
	if got := NormalizeAudioBitrate("999"); got != "0" {
		t.Fatalf("expected fallback 0, got %q", got)
	}

	args := BuildFormatArgs("720", "", "mp4")
	if len(args) < 2 || args[1] != "bestvideo[height<=720]+bestaudio/best[height<=720]/best" {
		t.Fatalf("unexpected 720p args: %+v", args)
	}
	mp3Args := BuildFormatArgs("audio-mp3", "192", "mp4")
	if len(mp3Args) < 7 || mp3Args[4] != "mp3" || mp3Args[6] != "192K" {
		t.Fatalf("unexpected mp3 192K args: %+v", mp3Args)
	}
	wavArgs := BuildFormatArgs("audio-wav", "320", "mp4")
	if len(wavArgs) != 5 || wavArgs[4] != "wav" {
		t.Fatalf("unexpected wav lossless args: %+v", wavArgs)
	}

	itemUpd, ok := ParseProgressLine("[download] Downloading item 3 of 12")
	if !ok || itemUpd.ItemIndex != 3 || itemUpd.ItemTotal != 12 {
		t.Fatalf("unexpected playlist item update: %+v (ok=%v)", itemUpd, ok)
	}
}

func TestZipDirectory(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "01 - Track.mp3"), []byte("fake-mp3-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(t.TempDir(), "playlist.zip")
	if err := ZipDirectory(src, zipPath); err != nil {
		t.Fatalf("ZipDirectory failed: %v", err)
	}
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if len(r.File) != 1 || r.File[0].Name != "01 - Track.mp3" {
		t.Fatalf("unexpected zip contents: %+v", r.File)
	}
}

func TestNeedsMP4Transcode(t *testing.T) {
	v, a := NeedsMP4Transcode(mp4CodecInfo{
		HasVideo: true, VideoCodec: "h264", PixFmt: "yuv420p",
		HasAudio: true, AudioCodec: "aac", AudioProfile: "LC",
	})
	if v || a {
		t.Fatalf("expected h264/yuv420p + aac LC to skip transcode, got v=%v a=%v", v, a)
	}

	v, a = NeedsMP4Transcode(mp4CodecInfo{
		HasVideo: true, VideoCodec: "vp9", PixFmt: "yuv420p",
		HasAudio: true, AudioCodec: "aac", AudioProfile: "HE-AAC",
	})
	if !v || !a {
		t.Fatalf("expected vp9 + HE-AAC to transcode both, got v=%v a=%v", v, a)
	}

	v, a = NeedsMP4Transcode(mp4CodecInfo{
		HasVideo: true, VideoCodec: "av1", PixFmt: "yuv420p10le",
		HasAudio: true, AudioCodec: "aac", AudioProfile: "LC",
	})
	if !v || a {
		t.Fatalf("expected av1 10-bit + aac LC to transcode video only, got v=%v a=%v", v, a)
	}

	v, a = NeedsMP4Transcode(mp4CodecInfo{
		HasVideo: true, VideoCodec: "h264", PixFmt: "yuv420p",
		HasAudio: true, AudioCodec: "opus", AudioProfile: "",
	})
	if v || !a {
		t.Fatalf("expected h264 + opus to transcode audio only, got v=%v a=%v", v, a)
	}
}
