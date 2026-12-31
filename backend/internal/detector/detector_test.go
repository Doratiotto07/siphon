package detector

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/vibexagencyoficial-bit/brave-video-downloader/internal/security"
)

func TestParseYTDLPJSONSelectsBestResolutionAndThumb(t *testing.T) {
	raw := []byte(`{
		"title": "Demo 4K",
		"webpage_url": "https://example.com/watch/1",
		"duration": 185,
		"ext": "webm",
		"thumbnail": "https://cdn.example.com/small.jpg",
		"thumbnails": [
			{"url": "https://cdn.example.com/sm.jpg", "width": 320, "height": 180},
			{"url": "https://cdn.example.com/hd.jpg", "width": 1280, "height": 720}
		],
		"formats": [
			{"format_id": "18", "vcodec": "avc1", "acodec": "mp4a", "width": 640, "height": 360, "fps": 30, "tbr": 500},
			{"format_id": "137", "vcodec": "avc1", "acodec": "none", "width": 1920, "height": 1080, "fps": 60, "tbr": 4200},
			{"format_id": "313", "vcodec": "vp9", "acodec": "none", "width": 3840, "height": 2160, "fps": 30, "tbr": 12000}
		]
	}`)

	items, err := ParseYTDLPJSON(raw, "https://example.com/watch/1", "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	got := items[0]
	if got.Height != 2160 || got.BestResolution != "2160p 4K" {
		t.Fatalf("expected 2160p 4K, got height=%d label=%q", got.Height, got.BestResolution)
	}
	if got.RawThumbURL != "https://cdn.example.com/hd.jpg" {
		t.Fatalf("expected best thumbnail, got %q", got.RawThumbURL)
	}
	if got.DRMProtected {
		t.Fatal("expected DRMProtected=false")
	}
	if len(got.Qualities) < 6 || got.Qualities[0].ID != "best" || got.Qualities[1].ID != "2160" || got.Qualities[len(got.Qualities)-1].ID != "audio-opus" {
		t.Fatalf("unexpected quality options: %+v", got.Qualities)
	}
}

func TestParseYTDLPPlaylistAndAudioOnly(t *testing.T) {
	playlistJSON := []byte(`{
		"_type": "playlist",
		"title": "Rock Classics",
		"webpage_url": "https://example.com/playlist?list=PL123",
		"entries": [
			{
				"title": "Track 1",
				"url": "https://example.com/watch?v=1",
				"duration": 210,
				"formats": [{"format_id": "251", "vcodec": "none", "acodec": "opus"}]
			},
			{
				"title": "Track 2",
				"url": "https://example.com/watch?v=2",
				"duration": 180,
				"formats": [{"format_id": "18", "vcodec": "avc1", "acodec": "mp4a", "height": 720}]
			}
		]
	}`)

	items, err := ParseYTDLPJSON(playlistJSON, "https://example.com/playlist?list=PL123", "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 1 playlist + 2 entries, got %d", len(items))
	}
	if !items[0].IsPlaylist || items[0].ItemCount != 2 || items[0].Ext != "zip" {
		t.Fatalf("unexpected playlist item: %+v", items[0])
	}
	if !items[1].IsAudioOnly || items[1].Ext != "mp3" || items[1].Qualities[0].ID != "audio-mp3" {
		t.Fatalf("expected track 1 audio-only mp3, got %+v", items[1])
	}
	if items[2].IsAudioOnly || items[2].Height != 720 {
		t.Fatalf("expected track 2 video 720p, got %+v", items[2])
	}
}

func TestParseYTDLPJSONDetectsAllDRM(t *testing.T) {
	raw := []byte(`{
		"title": "Protected",
		"webpage_url": "https://example.com/drm",
		"formats": [
			{"format_id": "1", "vcodec": "avc1", "height": 1080, "has_drm": true}
		]
	}`)

	items, err := ParseYTDLPJSON(raw, "https://example.com/drm", "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !items[0].DRMProtected || items[0].BestResolution != "DRM" {
		t.Fatalf("expected DRMProtected=true and label=DRM, got %+v", items[0])
	}
}

func TestFilterCandidatesRemovesSegmentsAndDupes(t *testing.T) {
	in := []Candidate{
		{URL: "https://cdn.example.com/video/seg-1.ts", MimeType: "video/mp2t"},
		{URL: "https://cdn.example.com/video/chunk.m4s", MimeType: "video/mp4"},
		{URL: "https://cdn.example.com/video/init.mp4", MimeType: "video/mp4"},
		{URL: "https://cdn.example.com/video/master.m3u8", MimeType: "application/vnd.apple.mpegurl"},
		{URL: "https://cdn.example.com/video/master.m3u8", MimeType: "application/vnd.apple.mpegurl"},
		{URL: "https://cdn.example.com/video/clip.mp4", MimeType: "video/mp4"},
	}

	got := FilterCandidates(in)
	if len(got) != 2 {
		t.Fatalf("expected 2 filtered candidates, got %d: %+v", len(got), got)
	}
	if got[0].URL != "https://cdn.example.com/video/master.m3u8" || got[1].URL != "https://cdn.example.com/video/clip.mp4" {
		t.Fatalf("unexpected candidates: %+v", got)
	}
}

func TestStripByteRangeParamsAndDecodeStreamMeta(t *testing.T) {
	chunk1 := "https://scontent.cdninstagram.com/v/video.mp4?_nc_ht=scontent&bytestart=0&byteend=742"
	chunk2 := "https://scontent.cdninstagram.com/v/video.mp4?_nc_ht=scontent&bytestart=743&byteend=9999"
	got := FilterCandidates([]Candidate{
		{URL: chunk1, MimeType: "video/mp4"},
		{URL: chunk2, MimeType: "video/mp4"},
	})
	if len(got) != 1 {
		t.Fatalf("expected byte-range chunks to dedupe into 1 URL, got %d: %+v", len(got), got)
	}
	if got[0].URL != "https://scontent.cdninstagram.com/v/video.mp4?_nc_ht=scontent" {
		t.Fatalf("expected stripped byte-range URL, got %q", got[0].URL)
	}

	// Base64 of {"vencode_tag":"dash_r2evevp9-r1gen2vp9_q90","xpv_asset_id":123456789,"bitrate":2500000}
	videoEFG := "eyJ2ZW5jb2RlX3RhZyI6ImRhc2hfajJlcmV2cDktcjFnZW4ydnA5X3E5MCIsInhwdl9hc3NldF9pZCI6MTIzNDU2Nzg5LCJiaXRyYXRlIjoyNTAwMDAwfQ=="
	vm := DecodeStreamMeta("https://scontent.cdninstagram.com/v/v.mp4?efg="+videoEFG, "video/mp4")
	if !vm.HasVideo || vm.HasAudio || vm.AssetID != "123456789" || vm.Bitrate != 2500000 {
		t.Fatalf("unexpected video meta: %+v", vm)
	}

	// Base64 of {"vencode_tag":"dash_ln_heaac_vbr3_audio","xpv_asset_id":123456789,"bitrate":96000}
	audioEFG := "eyJ2ZW5jb2RlX3RhZyI6ImRhc2hfbG5faGVhYWNfdmJyM19hdWRpbyIsInhwdl9hc3NldF9pZCI6MTIzNDU2Nzg5LCJiaXRyYXRlIjo5NjAwMH0="
	am := DecodeStreamMeta("https://scontent.cdninstagram.com/v/a.mp4?efg="+audioEFG, "video/mp4")
	if am.HasVideo || !am.HasAudio || am.AssetID != "123456789" {
		t.Fatalf("unexpected audio meta: %+v", am)
	}
}

func TestFilterCandidatesUniversalAudioVideoplaybackAndHLS(t *testing.T) {
	in := []Candidate{
		{URL: "https://cdn.example.com/track.mp3"},
		{URL: "https://rr3---sn.googlevideo.com/videoplayback?id=abc&mime=video%2Fmp4"},
		{URL: "https://cdn.example.com/stream/abc123.jpg", SourceType: "hls"},
		{URL: "https://cdn.example.com/thumb.jpg", MimeType: "image/jpeg"},
	}
	got := FilterCandidates(in)
	if len(got) != 3 {
		t.Fatalf("expected 3 media candidates (HLS, mp3, videoplayback), got %d: %+v", len(got), got)
	}
	if got[0].SourceType != "hls" {
		t.Fatalf("expected HLS manifest prioritized first, got %+v", got[0])
	}
	audioMeta := DecodeStreamMeta("https://cdn.example.com/track.mp3", "")
	if audioMeta.HasVideo || !audioMeta.HasAudio {
		t.Fatalf("expected audio-only meta for mp3, got %+v", audioMeta)
	}
	w := friendlyInspectWarning("yt-dlp failed: ERROR: [blogger.com] abc: Unable to extract JSON data; please report this issue on https://github.com/yt-dlp/yt-dlp/issues")
	if strings.Contains(w, "github.com/yt-dlp") {
		t.Fatalf("expected raw yt-dlp tracker message sanitized, got %q", w)
	}
}

func TestServicePutEvictsOldestBeyondCap(t *testing.T) {
	svc := NewService("yt-dlp", "ffmpeg", "ffprobe", t.TempDir(), nil, 0, 0)
	base := time.Now().Add(-time.Hour)
	first := svc.put(VideoItem{Title: "first", CreatedAt: base})
	for i := 1; i <= maxCachedVideos+15; i++ {
		svc.put(VideoItem{Title: "item", CreatedAt: base.Add(time.Duration(i) * time.Second)})
	}
	svc.mu.RLock()
	count := len(svc.items)
	svc.mu.RUnlock()
	if count > maxCachedVideos {
		t.Fatalf("cache grew past cap: got %d, max %d", count, maxCachedVideos)
	}
	if _, ok := svc.Get(first.ID); ok {
		t.Fatalf("expected oldest item %q to be evicted", first.ID)
	}
}

func TestFilterCandidatesRejectsYouTubeUMPAndKeepsBloggerProgressive(t *testing.T) {
	in := []Candidate{
		{URL: "https://rr1---sn-abc.googlevideo.com/videoplayback?expire=123&id=o-ABC&ump=1&sabr=1&rn=1&rbuf=0", MimeType: "application/vnd.yt-ump"},
		{URL: "https://rr2---sn-abc.googlevideo.com/videoplayback?expire=123&id=o-ABC&mime=video%2Fmp4&range=0-65535", MimeType: "video/mp4"},
		{URL: "https://rr3---sn-abc.googlevideo.com/videoplayback?id=abc&mime=video%2Fmp4", MimeType: "video/mp4"},
	}
	got := FilterCandidates(in)
	if len(got) != 1 {
		t.Fatalf("expected only progressive Blogger/anime videoplayback candidate to remain, got %d: %+v", len(got), got)
	}
	if !strings.Contains(got[0].URL, "id=abc") {
		t.Fatalf("unexpected remaining candidate: %+v", got[0])
	}
}

func TestInspectYouTubeDoesNotFallbackToVideoplaybackWhenYTDLPMissing(t *testing.T) {
	val := security.NewURLValidator()
	svc := NewService("nonexistent-yt-dlp-binary-for-test", "", "", t.TempDir(), val, 5*time.Second, time.Minute)
	resp, err := svc.Inspect(context.Background(), InspectRequest{
		PageURL:   "https://www.youtube.com/watch?v=jNQXAC9IVRw",
		PageTitle: "Me at the zoo - YouTube",
		Candidates: []Candidate{
			{URL: "https://rr3---sn.googlevideo.com/videoplayback?id=abc&mime=video%2Fmp4", SourceType: "direct", MimeType: "video/mp4"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected inspect error: %v", err)
	}
	if len(resp.Videos) != 0 {
		t.Fatalf("expected 0 fallback videos on YouTube when yt-dlp is missing, got %d: %+v", len(resp.Videos), resp.Videos)
	}
	if !strings.Contains(strings.ToLower(resp.Warning), "yt-dlp") {
		t.Fatalf("expected actionable yt-dlp warning, got %q", resp.Warning)
	}
}
