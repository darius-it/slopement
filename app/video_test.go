package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"slopement/kit"
	"slopement/model"
	"slopement/model/mock"
)

func TestVideoMessagesUsePlayableTiles(t *testing.T) {
	a := New(mock.New(time.Now()), nil)
	for _, ev := range []model.Event{
		{ID: "$clip", Kind: model.EventMedia, Body: "clip.mp4", Media: []model.Media{{Kind: model.MediaVideo, Name: "clip.mp4", URL: "mxc://example.org/video"}}},
		{ID: "$link", Kind: model.EventText, Body: "https://example.org/clip.mp4"},
	} {
		_, media, _ := a.content(ev)
		if len(media) != 1 || media[0].Kind != kit.MediaVideo || media[0].W <= media[0].H || media[0].Video == nil {
			t.Errorf("%s: want a playable, landscape video tile; got %+v", ev.ID, media)
		}
	}
}

func TestSpoilerVideoRevealsBeforePlayback(t *testing.T) {
	src := &inlineVideoTestSource{Source: mock.New(time.Now()), spoiler: true}
	a := New(src, nil)
	a.open("!crit")
	tt := ui.NewTester(a.View, 1100, 780)
	settle(tt)
	if err := tt.Click("Test pattern.mp4"); err != nil {
		t.Fatal(err)
	}
	if a.playingVideo != nil {
		t.Fatal("revealing a spoiler unexpectedly started playback")
	}
	if err := tt.Click("Test pattern.mp4"); err != nil {
		t.Fatal(err)
	}
	if a.playingVideo == nil {
		t.Fatal("clicking the revealed video did not start playback")
	}
}

func TestNativeVideoPlaysInline(t *testing.T) {
	if os.Getenv("SLOPEMENT_TEST_NATIVE_VIDEO") != "1" {
		t.Skip("requires system video codecs")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal("native video test requires ffmpeg to generate its local fixture")
	}
	clip := filepath.Join(t.TempDir(), "pattern.mp4")
	if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25:duration=5", "-c:v", "mpeg4", clip).CombinedOutput(); err != nil {
		t.Fatalf("generate test video: %v: %s", err, out)
	}
	data, err := os.ReadFile(clip)
	if err != nil {
		t.Fatal(err)
	}
	seed := mock.New(time.Now())
	src := &inlineVideoTestSource{Source: seed, clip: data}
	a := New(src, nil)
	updates := make(chan func(), 8)
	a.runUI = func(f func()) { updates <- f }
	a.open("!crit")
	tt := ui.NewTester(a.View, 1100, 780)
	settle(tt)
	if err := tt.Click("Test pattern.mp4"); err != nil {
		t.Fatal(err)
	}
	if a.viewer {
		t.Fatal("video opened a fullscreen viewer instead of playing inline")
	}
	defer a.closeInlineVideo()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case f := <-updates:
			f()
		default:
		}
		tt.Frame()
		if v := a.playingVideo; v != nil && v.player != nil {
			if err := v.player.Err(); err != nil {
				t.Fatal(err)
			}
			if v.player.Ready() && v.player.Position() > 200*time.Millisecond {
				if w, h := v.player.Size(); w != 320 || h != 180 {
					t.Fatalf("wrong rendered dimensions: %dx%d", w, h)
				}
				snap(t, "slopement-video-playing", tt)
				if err := tt.Click("Pause video"); err != nil || v.player.Playing() {
					t.Fatalf("pause failed: %v", err)
				}
				seek, ok := tt.AccessByRole(ui.RoleSlider, "Video timeline")
				if !ok || !seek.Focusable || seek.Bounds.W <= 0 {
					t.Fatalf("missing usable seek slider: %+v", seek)
				}
				tt.ClickAt(seek.Bounds.X+seek.Bounds.W*0.67, seek.Bounds.Y+seek.Bounds.H/2)
				for until := time.Now().Add(2 * time.Second); v.player.Position() < 3*time.Second && time.Now().Before(until); {
					tt.Frame()
					time.Sleep(20 * time.Millisecond)
				}
				if v.player.Position() < 3*time.Second || v.player.Playing() {
					t.Fatalf("seeking did not advance the paused playhead: %v", v.player.Position())
				}
				if err := tt.Click("Play video"); err != nil || !v.player.Playing() {
					t.Fatalf("resume failed: %v", err)
				}
				a.open("!trip")
				settle(tt)
				if a.viewer || a.playingVideo != nil {
					t.Fatal("leaving the room did not release the inline player")
				}
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no decoded video reached the inline player: %+v", a.playingVideo)
}

type inlineVideoTestSource struct {
	*mock.Source
	clip    []byte
	spoiler bool
}

func (s *inlineVideoTestSource) Timeline(room string) []model.Event {
	if room != "!crit" {
		return s.Source.Timeline(room)
	}
	return []model.Event{{ID: "$test-clip", Room: room, Sender: s.Me().ID, Time: time.Now(),
		Kind: model.EventMedia, Body: "Test pattern.mp4",
		Media: []model.Media{{Kind: model.MediaVideo, Name: "Test pattern.mp4", Mime: "video/mp4", Local: s.clip, Spoiler: s.spoiler}},
	}}
}
