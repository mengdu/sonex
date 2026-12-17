package audio

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFFTPeakAccuracyAndNoiseGate(t *testing.T) {
	a := NewAnalyser()
	a.Smoothing = 0 // immediate response for exact bin check

	// Silence stays 0 due to MinDecibels noise gate.
	var bins [BinCount]uint8
	silence := make([]float32, FFTSize)
	a.Process(silence, &bins)
	for i, b := range bins {
		if b != 0 {
			t.Fatalf("silence bin %d = %d, want 0", i, b)
		}
	}

	// Pure bin 24 sine wave at -34 dBFS so mainlobe does not clip MaxDecibels (-30 dB).
	const targetBin = 24
	samples := make([]float32, FFTSize)
	for i := range samples {
		samples[i] = float32(0.02 * math.Sin(2*math.Pi*float64(targetBin)*float64(i)/float64(FFTSize)))
	}
	a.Process(samples, &bins)

	peakBin := 0
	var peakVal uint8
	for i, b := range bins {
		if b > peakVal {
			peakVal = b
			peakBin = i
		}
	}
	if peakBin != targetBin || peakVal < 150 {
		t.Fatalf("peak bin = %d (val=%d), want bin %d with high magnitude", peakBin, peakVal, targetBin)
	}
}

func TestBeatDetectorAndKickEnvelope(t *testing.T) {
	d := NewBeatDetector()
	var silent [BinCount]uint8
	for range 20 {
		d.Step(&silent, 1.0/60.0)
	}

	// Inject a sharp kick transient in bins 1..3.
	var kick [BinCount]uint8
	kick[1] = 240
	kick[2] = 230
	kick[3] = 180
	var out BeatOutput
	for range 3 {
		out = d.Step(&kick, 1.0/60.0)
	}
	// Release back so peak detection triggers on downward turn.
	out = d.Step(&silent, 1.0/60.0)
	if out.KickEnvelope <= 0.1 {
		t.Fatalf("KickEnvelope = %v, expected > 0.1 on kick onset", out.KickEnvelope)
	}

	// Verify DeriveKickFollowLowBands respects disabled bands.
	sub, bass := DeriveKickFollowLowBands(out.KickEnvelope, 0.5, 0.5, [8]float64{90, 92, 50, 50, 50, 50, 50, 48}, [8]bool{false, true, true, true, true, true, true, true})
	if sub != 0 || bass <= 0 {
		t.Fatalf("DeriveKickFollowLowBands sub=%v bass=%v, want sub=0, bass>0", sub, bass)
	}
}

func TestTapDecoderFrameIndexedSync(t *testing.T) {
	dec := NewDemoDecoder()
	tap := NewTapDecoder(dec, nil)

	// Simulate player decoding 4096 frames ahead.
	buf := make([]float32, 4096*dec.Channels())
	if _, err := tap.Read(buf); err != nil {
		t.Fatalf("tap.Read: %v", err)
	}

	win := make([]float32, FFTSize)
	if !tap.ReadWindowAt(2048, win) {
		t.Fatal("ReadWindowAt(2048) returned false")
	}
	var energy float64
	for _, s := range win {
		energy += float64(s * s)
	}
	if energy <= 0 {
		t.Fatal("expected non-zero energy in demo tap window")
	}

	// Seeking resets ring history cleanly.
	if err := tap.SetPosition(0); err != nil {
		t.Fatalf("SetPosition: %v", err)
	}
	if tap.ReadWindowAt(2048, win) {
		t.Fatal("ReadWindowAt after seek to 0 should return false before re-read")
	}
}

func TestDemoDecoderBounded(t *testing.T) {
	dec := NewDemoDecoder()
	buf := make([]float32, 4096)
	n, err := dec.Read(buf)
	if err != nil || n != len(buf) {
		t.Fatalf("DemoDecoder.Read n=%d err=%v", n, err)
	}
	for i, s := range buf {
		if math.IsNaN(float64(s)) || s < -1 || s > 1 {
			t.Fatalf("invalid sample at %d: %v", i, s)
		}
	}
}

func TestParseLRCAndActiveLyric(t *testing.T) {
	lines := ParseBilingualLRC(DemoLRC, "")
	if len(lines) != 4 {
		t.Fatalf("parsed %d lines, want 4", len(lines))
	}
	idx, line, prog := ActiveLyric(lines, 6.0)
	if idx != 1 || line.Time != 4.0 || prog < 0.49 || prog > 0.51 {
		t.Fatalf("ActiveLyric(6.0) = idx=%d time=%v prog=%v", idx, line.Time, prog)
	}
}

func TestDemoDecoderEndsWithEOFAndRewinds(t *testing.T) {
	dec := NewDemoDecoder()
	buf := make([]float32, 4096*dec.Channels())
	var totalFrames int64
	for {
		n, err := dec.Read(buf)
		totalFrames += int64(n / dec.Channels())
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("DemoDecoder.Read err = %v", err)
		}
		if n == 0 {
			t.Fatal("DemoDecoder.Read returned 0 without io.EOF")
		}
	}
	if totalFrames != dec.Len() {
		t.Fatalf("DemoDecoder decoded %d frames, want %d", totalFrames, dec.Len())
	}
	n, err := dec.Read(buf)
	if n != 0 || err != io.EOF {
		t.Fatalf("DemoDecoder.Read after EOF = (%d, %v), want (0, io.EOF)", n, err)
	}

	if err := dec.SetPosition(0); err != nil {
		t.Fatalf("SetPosition(0): %v", err)
	}
	n, err = dec.Read(buf)
	if err != nil || n == 0 {
		t.Fatalf("DemoDecoder.Read after rewind = (%d, %v), want non-zero, nil", n, err)
	}
}

type trailingErrDecoder struct {
	lenFrames int64
	pos       int64
}

func (d *trailingErrDecoder) SampleRate() int { return 44100 }
func (d *trailingErrDecoder) Channels() int   { return 2 }
func (d *trailingErrDecoder) Len() int64      { return d.lenFrames }
func (d *trailingErrDecoder) SetPosition(frame int64) error {
	d.pos = frame
	return nil
}
func (d *trailingErrDecoder) Read(buf []float32) (int, error) {
	if d.pos >= d.lenFrames {
		return 0, errors.New("trailing invalid sync")
	}
	frames := min(len(buf)/2, int(d.lenFrames-d.pos))
	for i := range frames * 2 {
		buf[i] = 0.1
	}
	d.pos += int64(frames)
	if d.pos >= d.lenFrames {
		return frames * 2, errors.New("trailing invalid sync")
	}
	return frames * 2, nil
}

func TestTapDecoderTrailingErrorAfterLenBecomesEOF(t *testing.T) {
	tap := NewTapDecoder(&trailingErrDecoder{lenFrames: 64}, nil)
	buf := make([]float32, 128)
	n, err := tap.Read(buf)
	if n != 128 || err != io.EOF {
		t.Fatalf("TapDecoder.Read = (%d, %v), want (128, io.EOF)", n, err)
	}
	if got := tap.DecodedFrames(); got != 64 {
		t.Fatalf("DecodedFrames = %d, want 64", got)
	}
}

func writeShortWAV(t *testing.T, path string, frames int) {
	t.Helper()
	const (
		rate          = 22050
		channels      = 1
		bitsPerSample = 16
	)
	dataSize := frames * channels * (bitsPerSample / 8)
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], channels)
	binary.LittleEndian.PutUint32(buf[24:28], rate)
	binary.LittleEndian.PutUint32(buf[28:32], rate*channels*(bitsPerSample/8))
	binary.LittleEndian.PutUint16(buf[32:34], channels*(bitsPerSample/8))
	binary.LittleEndian.PutUint16(buf[34:36], bitsPerSample)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))
	if err := os.WriteFile(path, buf, 0644); err != nil {
		t.Fatalf("write wav %s: %v", path, err)
	}
}

func TestControllerOnEndFiresAndReplayWorks(t *testing.T) {
	wavPath := filepath.Join(t.TempDir(), "short.wav")
	writeShortWAV(t, wavPath, 2600) // ~0.12s at 22050 Hz

	c := NewController()
	defer c.Close()

	ended := make(chan struct{}, 4)
	c.OnEnd = func() {
		ended <- struct{}{}
	}

	if err := c.LoadFile(wavPath, true); err != nil {
		t.Fatalf("LoadFile: %v", err)
	}

	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first OnEnd")
	}

	c.Replay()

	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for second OnEnd after Replay")
	}
}
