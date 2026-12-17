package audio

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	mygoaudio "github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/aiff"
	_ "github.com/egoist/mygo/audio/mp4"
	"github.com/egoist/mygo/plugins/audiocapture"
)

type SourceMode string

const (
	ModeDemo   SourceMode = "demo"
	ModeFile   SourceMode = "file"
	ModeMic    SourceMode = "mic"
	ModeSystem SourceMode = "system"
)

// Controller manages Demo Synth, Local File playback, Microphone, and System Audio loopback.
type Controller struct {
	mu         sync.Mutex
	mode       SourceMode
	trackTitle string
	filePath   string
	volume     float64
	playing    bool
	player     *mygoaudio.Player
	tap        *TapDecoder
	releaseNP  func()
	rec        *audiocapture.Recorder
	capRing    []float32
	capHead    int
	capCount   int
	capRate    int
	lyrics     []LyricLine
	lastErr    string
	OnEnd      func()
	releaseEnd func()
	gen        uint64
}

func NewController() *Controller {
	return &Controller{
		mode:    ModeDemo,
		volume:  0.85,
		capRing: make([]float32, 4096),
		capRate: 48000,
	}
}

func (c *Controller) Mode() SourceMode {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mode
}

func (c *Controller) TrackTitle() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.trackTitle
}

func (c *Controller) Playing() bool {
	c.mu.Lock()
	p := c.player
	mode := c.mode
	playing := c.playing
	c.mu.Unlock()
	if mode == ModeDemo || mode == ModeFile {
		if p != nil {
			return p.Playing()
		}
		return false
	}
	return playing
}

func (c *Controller) Position() time.Duration {
	c.mu.Lock()
	p := c.player
	c.mu.Unlock()
	if p != nil {
		return p.Position()
	}
	return 0
}

func (c *Controller) Duration() time.Duration {
	c.mu.Lock()
	p := c.player
	c.mu.Unlock()
	if p != nil {
		return p.Duration()
	}
	return 0
}

func (c *Controller) Lyrics() []LyricLine {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]LyricLine, len(c.lyrics))
	copy(out, c.lyrics)
	return out
}

func (c *Controller) SetLyricsLRC(text string) {
	lines := ParseBilingualLRC(text, "")
	c.mu.Lock()
	c.lyrics = lines
	c.mu.Unlock()
}

func (c *Controller) SetVolume(v float64) {
	v = clampRange(v, 0, 1)
	c.mu.Lock()
	c.volume = v
	p := c.player
	c.mu.Unlock()
	if p != nil {
		p.SetVolume(v)
	}
}

func (c *Controller) Volume() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.volume
}

func (c *Controller) stopLocked() {
	c.gen++
	if c.releaseEnd != nil {
		c.releaseEnd()
		c.releaseEnd = nil
	}
	if c.releaseNP != nil {
		c.releaseNP()
		c.releaseNP = nil
	}
	if c.player != nil {
		c.player.Close()
		c.player = nil
	}
	c.tap = nil
	if c.rec != nil {
		c.rec.RequestStop()
		_ = c.rec.Close()
		c.rec = nil
	}
	c.playing = false
	c.capHead = 0
	c.capCount = 0
}

func (c *Controller) attachEndLocked(p *mygoaudio.Player, tap *TapDecoder, title string) {
	if c.OnEnd == nil {
		return
	}
	onEnd := c.OnEnd
	gen := c.gen
	c.releaseEnd = p.OnEnd(func() {
		if err := p.Err(); err != nil {
			decoded := int64(0)
			if tap != nil {
				decoded = tap.DecodedFrames()
			}
			slog.Warn("audio playback ended with decoder error", "track", title, "decodedFrames", decoded, "err", err)
			if decoded == 0 {
				return
			}
		}
		c.mu.Lock()
		active := c.gen == gen && c.player == p
		c.mu.Unlock()
		if active {
			onEnd()
		}
	})
}

// StartDemo loads the built-in procedural demo track (paused or playing).
func (c *Controller) StartDemo(autoPlay bool) {
	c.mu.Lock()
	c.stopLocked()
	dec := NewDemoDecoder()
	tap := NewTapDecoder(dec, nil)
	p := mygoaudio.NewPlayer(tap)
	p.SetPrimary(true).SetVolume(c.volume)
	c.mode = ModeDemo
	c.trackTitle = "Built-in Demo · Neon Topography (120 BPM)"
	c.filePath = ""
	c.tap = tap
	c.player = p
	c.lyrics = ParseBilingualLRC(DemoLRC, "")
	c.lastErr = ""
	c.releaseNP = mygo.NowPlaying.Control(p)
	c.attachEndLocked(p, tap, c.trackTitle)
	mygo.NowPlaying.Set(mygo.NowPlayingInfo{
		Title:  "Neon Topography (Demo)",
		Artist: "Sonex Synth",
	})
	if autoPlay {
		p.Play()
		c.playing = true
		mygo.NowPlaying.Sync()
	}
	c.mu.Unlock()
}

// LoadFile opens an audio file from disk, auto-detecting a matching .lrc sidecar if present.
func (c *Controller) LoadFile(path string, autoPlay bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	dec, _, err := mygoaudio.NewDecoder(f)
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}

	tap := NewTapDecoder(dec, f)
	p := mygoaudio.NewPlayer(tap)

	var lrcLines []LyricLine
	ext := filepath.Ext(path)
	lrcPath := strings.TrimSuffix(path, ext) + ".lrc"
	if data, lerr := os.ReadFile(lrcPath); lerr == nil {
		lrcLines = ParseBilingualLRC(string(data), "")
	}

	title := strings.TrimSuffix(filepath.Base(path), ext)

	c.mu.Lock()
	c.stopLocked()
	p.SetPrimary(true).SetVolume(c.volume)
	c.mode = ModeFile
	c.filePath = path
	c.trackTitle = title
	c.tap = tap
	c.player = p
	c.lyrics = lrcLines
	c.lastErr = ""
	c.releaseNP = mygo.NowPlaying.Control(p)
	c.attachEndLocked(p, tap, title)
	mygo.NowPlaying.Set(mygo.NowPlayingInfo{
		Title:  title,
		Artist: "Local Track",
	})
	if autoPlay {
		p.Play()
		c.playing = true
		mygo.NowPlaying.Sync()
	}
	c.mu.Unlock()
	return nil
}

// StartCapture starts microphone or system audio loopback capture via plugins/audiocapture.
func (c *Controller) StartCapture(systemAudio bool) error {
	c.mu.Lock()
	c.stopLocked()
	c.mu.Unlock()

	opts := audiocapture.Options{
		SystemAudio:   systemAudio,
		Format:        audiocapture.PresetStudio,
		FrameDuration: 10 * time.Millisecond,
		HighPass:      true,
	}
	if systemAudio {
		opts.ExcludePIDs = []int{os.Getpid()}
	}
	opts.OnSamples = func(samples []float32, info audiocapture.FrameInfo) {
		ch := max(1, info.Format.Channels)
		frames := len(samples) / ch
		c.mu.Lock()
		c.capRate = max(1, info.Format.SampleRate)
		for f := range frames {
			var mono float32
			base := f * ch
			if ch == 1 {
				mono = samples[base]
			} else {
				var sum float32
				for k := range ch {
					sum += samples[base+k]
				}
				mono = sum / float32(ch)
			}
			c.capRing[c.capHead] = mono
			c.capHead = (c.capHead + 1) % len(c.capRing)
			if c.capCount < len(c.capRing) {
				c.capCount++
			}
		}
		c.mu.Unlock()
	}

	rec, err := audiocapture.Open(opts)
	if err != nil {
		return err
	}
	if err := rec.Start(); err != nil {
		_ = rec.Close()
		return err
	}

	c.mu.Lock()
	c.rec = rec
	if systemAudio {
		c.mode = ModeSystem
		c.trackTitle = "System Audio Loopback (Live)"
	} else {
		c.mode = ModeMic
		c.trackTitle = "Microphone Input (Live)"
	}
	c.lyrics = nil
	c.playing = true
	c.lastErr = ""
	c.mu.Unlock()

	// Drain ReadFloat32 in background so SPSC buffer stays clean.
	go func() {
		buf := make([]float32, 2048)
		for {
			if _, rerr := rec.ReadFloat32(context.Background(), buf); rerr != nil {
				return
			}
		}
	}()
	return nil
}

func (c *Controller) TogglePlay() {
	c.mu.Lock()
	mode := c.mode
	p := c.player
	if mode == ModeDemo || mode == ModeFile {
		if p != nil {
			if p.Playing() {
				p.Pause()
				c.playing = false
			} else {
				p.Play()
				c.playing = true
			}
			mygo.NowPlaying.Sync()
		}
		c.mu.Unlock()
		return
	}
	// In capture modes, toggle pauses visual consumption.
	c.playing = !c.playing
	c.mu.Unlock()
}

func (c *Controller) Play() {
	c.mu.Lock()
	if (c.mode == ModeDemo || c.mode == ModeFile) && c.player != nil {
		c.player.Play()
		c.playing = true
		mygo.NowPlaying.Sync()
	} else if c.mode == ModeMic || c.mode == ModeSystem {
		c.playing = true
	}
	c.mu.Unlock()
}

func (c *Controller) Pause() {
	c.mu.Lock()
	if (c.mode == ModeDemo || c.mode == ModeFile) && c.player != nil {
		c.player.Pause()
		c.playing = false
		mygo.NowPlaying.Sync()
	} else {
		c.playing = false
	}
	c.mu.Unlock()
}

func (c *Controller) Seek(pos time.Duration) {
	c.mu.Lock()
	p := c.player
	c.mu.Unlock()
	if p != nil {
		p.Seek(pos)
		mygo.NowPlaying.Sync()
	}
}

// Replay rewinds the active Demo or File track to the start and resumes playback.
func (c *Controller) Replay() {
	c.mu.Lock()
	if (c.mode == ModeDemo || c.mode == ModeFile) && c.player != nil {
		c.player.Seek(0)
		c.player.Play()
		c.playing = true
		mygo.NowPlaying.Sync()
	}
	c.mu.Unlock()
}

// ReadAnalysisSamples fills dst (length 1024) with PCM aligned to the currently heard audio frame.
func (c *Controller) ReadAnalysisSamples(dst []float32) bool {
	c.mu.Lock()
	mode := c.mode
	p := c.player
	tap := c.tap
	playing := c.playing
	c.mu.Unlock()

	if len(dst) == 0 {
		return false
	}

	switch mode {
	case ModeDemo, ModeFile:
		if p == nil || tap == nil || !p.Playing() {
			return false
		}
		pos := p.Position()
		heardFrame := int64(pos.Seconds() * float64(tap.SampleRate()))
		if heardFrame < 1 {
			heardFrame = int64(len(dst))
		}
		return tap.ReadWindowAt(heardFrame, dst)
	case ModeMic, ModeSystem:
		if !playing {
			return false
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.capCount == 0 {
			return false
		}
		n := min(len(dst), c.capCount)
		ringLen := len(c.capRing)
		start := (c.capHead - n + ringLen) % ringLen
		for i := range len(dst) {
			if i < len(dst)-n {
				dst[i] = 0
			} else {
				idx := (start + i - (len(dst) - n)) % ringLen
				dst[i] = c.capRing[idx]
			}
		}
		return true
	}
	return false
}

func (c *Controller) Close() {
	c.mu.Lock()
	c.stopLocked()
	c.mu.Unlock()
}
