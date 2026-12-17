package audio

import (
	"io"
	"sync"

	mygoaudio "github.com/egoist/mygo/audio"
)

// TapDecoder wraps an audio.Decoder and records mono PCM samples indexed by source frame.
// Because mygo/audio.NewPlayer pre-decodes ~1 second ahead, ReadWindowAt lets the
// visualizer read samples aligned with Player.Position() (what is actually heard).
type TapDecoder struct {
	inner    mygoaudio.Decoder
	closer   io.Closer
	channels int
	rate     int

	mu           sync.Mutex
	ring         []float32 // circular buffer indexed by frame % capFrames
	capFrames    int64
	writeFrame   int64 // next frame index to write
	readPos      int64 // current decoder frame position
	totalDecoded int64 // total decoded frames since last reset/seek
}

// NewTapDecoder creates a TapDecoder holding ~4 seconds of mono PCM history.
func NewTapDecoder(inner mygoaudio.Decoder, closer io.Closer) *TapDecoder {
	rate := max(1, inner.SampleRate())
	ch := max(1, inner.Channels())
	capFrames := int64(rate * 4)
	if capFrames < int64(FFTSize*2) {
		capFrames = int64(FFTSize * 2)
	}
	return &TapDecoder{
		inner:     inner,
		closer:    closer,
		channels:  ch,
		rate:      rate,
		ring:      make([]float32, capFrames),
		capFrames: capFrames,
	}
}

func (t *TapDecoder) SampleRate() int { return t.rate }
func (t *TapDecoder) Channels() int   { return t.channels }
func (t *TapDecoder) Len() int64      { return t.inner.Len() }

func (t *TapDecoder) SetPosition(frame int64) error {
	err := t.inner.SetPosition(frame)
	if err == nil {
		t.mu.Lock()
		t.readPos = frame
		t.writeFrame = frame
		t.totalDecoded = 0
		clear(t.ring)
		t.mu.Unlock()
	}
	return err
}

func (t *TapDecoder) Read(buf []float32) (int, error) {
	n, err := t.inner.Read(buf)
	if n > 0 {
		frames := n / t.channels
		t.mu.Lock()
		for f := range frames {
			base := f * t.channels
			var mono float32
			if t.channels == 1 {
				mono = buf[base]
			} else {
				var sum float32
				for c := range t.channels {
					sum += buf[base+c]
				}
				mono = sum / float32(t.channels)
			}
			idx := t.writeFrame % t.capFrames
			if idx < 0 {
				idx += t.capFrames
			}
			t.ring[idx] = mono
			t.writeFrame++
		}
		t.readPos += int64(frames)
		t.totalDecoded += int64(frames)
		t.mu.Unlock()
	}
	if err != nil && err != io.EOF {
		if total := t.inner.Len(); total > 0 {
			t.mu.Lock()
			reachedEnd := t.readPos >= total
			t.mu.Unlock()
			if reachedEnd {
				err = io.EOF
			}
		}
	}
	return n, err
}

// DecodedFrames returns how many frames have been decoded since open or seek.
func (t *TapDecoder) DecodedFrames() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.totalDecoded
}

func (t *TapDecoder) Close() error {
	if t.closer != nil {
		return t.closer.Close()
	}
	if c, ok := t.inner.(io.Closer); ok {
		return c.Close()
	}
	return nil
}

// ReadWindowAt fills dst with the mono window [heardFrame - len(dst), heardFrame).
// Returns false if the requested window has not been decoded yet or has already been overwritten.
func (t *TapDecoder) ReadWindowAt(heardFrame int64, dst []float32) bool {
	want := int64(len(dst))
	if want == 0 {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.writeFrame <= 0 {
		return false
	}
	end := min(heardFrame, t.writeFrame)
	if end <= 0 {
		return false
	}
	start := end - want
	oldest := t.writeFrame - t.capFrames
	if end < oldest {
		return false
	}

	for i := range want {
		f := start + i
		if f < 0 || f < oldest || f >= t.writeFrame {
			dst[i] = 0
			continue
		}
		idx := f % t.capFrames
		if idx < 0 {
			idx += t.capFrames
		}
		dst[i] = t.ring[idx]
	}
	return true
}
