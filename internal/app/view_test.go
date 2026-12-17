package app

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"sonex/internal/audio"
	"sonex/internal/config"
	"sonex/internal/visualizer"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func testApp() *App {
	cfg := config.DefaultConfig()
	a := newWithConfig(cfg)
	a.audioCtrl.StartDemo(false)
	a.syncAudioSignals()
	return a
}

func TestAboutMenuOffersUpdates(t *testing.T) {
	a := testApp()
	defer a.Shutdown()
	tt := ui.NewTester(a.view, defaultWinWidth, defaultWinHeight)
	tt.SetTitleBar(ui.TitleBar{Height: 40, Left: 78, Bottom: 40})
	tt.Frame()
	if err := tt.Click("About Sonex"); err != nil {
		t.Fatalf("open About menu: %v", err)
	}
	if got, want := tt.Menu(), []string{"About Sonex", "Check for Updates…"}; !slices.Equal(got, want) {
		t.Fatalf("About menu = %q, want %q", got, want)
	}
	for _, item := range tt.SystemMenu().Items {
		if !item.Enabled {
			t.Fatalf("About menu item %q is disabled", item.Label)
		}
	}
}

func TestControlDrawerScrollbarClearanceAndNoFallthrough(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, defaultWinWidth, defaultWinHeight)
	tt.SetTitleBar(ui.TitleBar{Height: 40, Left: 78, Bottom: 40})
	tt.Frame()

	if err := tt.Click("Controls"); err != nil {
		t.Fatalf("click Controls: %v", err)
	}
	tt.Frame()

	scrollInfo, ok := tt.AccessNamed("Controls scroll")
	if !ok {
		t.Fatal("missing Controls scroll view")
	}

	// 1. Audio tab slider clears the 10-DIP scrollbar track on the right.
	beatSlider, ok := tt.AccessByRole(ui.RoleSlider, "Beat Sensitivity")
	if !ok {
		t.Fatal("missing Beat Sensitivity slider")
	}
	if beatSlider.Bounds.X+beatSlider.Bounds.W > scrollInfo.Bounds.X+scrollInfo.Bounds.W-10 {
		t.Fatalf("Beat Sensitivity slider (%+v) overlaps 10-DIP scrollbar track of %+v", beatSlider.Bounds, scrollInfo.Bounds)
	}

	// 2. Switch to EQ tab (tall scrollable content) and verify slider clearance.
	if err := tt.Click("EQ"); err != nil {
		t.Fatalf("click EQ tab: %v", err)
	}
	tt.Frame()

	subSlider, ok := tt.AccessByRole(ui.RoleSlider, "Sub Bass · Center")
	if !ok {
		t.Fatal("missing Sub Bass · Center slider")
	}
	if subSlider.Bounds.X+subSlider.Bounds.W > scrollInfo.Bounds.X+scrollInfo.Bounds.W-10 {
		t.Fatalf("Sub Bass slider (%+v) overlaps 10-DIP scrollbar track of %+v", subSlider.Bounds, scrollInfo.Bounds)
	}
	startY := subSlider.Bounds.Y

	// 3. Hover & scroll over non-interactive text/padding must never fall through to the 3D canvas.
	pt := ui.Point{X: scrollInfo.Bounds.X + 16, Y: scrollInfo.Bounds.Y + 12}
	tt.MoveTo(pt)
	tt.Frame()
	if tt.Cursor() == s.CursorGrab {
		t.Fatal("cursor fell through drawer to canvas CursorGrab on hover")
	}

	for step := range 8 {
		tt.Wheel(pt, 0, 24, true, 0)
		tt.Frame()
		if tt.Cursor() == s.CursorGrab {
			t.Fatalf("cursor fell through drawer to canvas CursorGrab during wheel step %d", step)
		}
	}

	afterSlider, ok := tt.AccessByRole(ui.RoleSlider, "Sub Bass · Center")
	if ok && !afterSlider.Offscreen && afterSlider.Bounds.Y >= startY {
		t.Fatalf("expected EQ scroll view to scroll Sub Bass slider upward from %v, got %v", startY, afterSlider.Bounds.Y)
	}

	// 4. Dragging and clicking empty space inside the drawer must not orbit camera or spawn ripples.
	startYaw := a.renderer.Camera.Yaw
	tt.Drag(pt, ui.Point{X: pt.X + 80, Y: pt.Y + 40})
	tt.Frame()
	if a.renderer.Camera.Yaw != startYaw {
		t.Fatalf("dragging inside drawer orbited camera yaw from %v to %v", startYaw, a.renderer.Camera.Yaw)
	}

	a.renderer.Entities.Ripples = [visualizer.MaxRipples]visualizer.Ripple{}
	tt.ClickAt(pt)
	tt.Frame()
	for i, rip := range a.renderer.Entities.Ripples {
		if rip.Active {
			t.Fatalf("clicking empty space inside drawer spawned ripple[%d]", i)
		}
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func writeTestWAV(t *testing.T, path string) {
	t.Helper()
	writeTestWAVFrames(t, path, 44100) // 2.0s
}

func writeTestWAVFrames(t *testing.T, path string, frames int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	const (
		sampleRate    = 22050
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
	binary.LittleEndian.PutUint16(buf[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:24], channels)
	binary.LittleEndian.PutUint32(buf[24:28], sampleRate)
	binary.LittleEndian.PutUint32(buf[28:32], sampleRate*channels*(bitsPerSample/8))
	binary.LittleEndian.PutUint16(buf[32:34], channels*(bitsPerSample/8))
	binary.LittleEndian.PutUint16(buf[34:36], bitsPerSample)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))
	if err := os.WriteFile(path, buf, 0644); err != nil {
		t.Fatalf("write wav %s: %v", path, err)
	}
}

func TestPlaylistDefaultFolderLoadAndPlay(t *testing.T) {
	a := testApp()
	defer a.Shutdown()

	tt := ui.NewTester(a.view, defaultWinWidth, defaultWinHeight)
	tt.SetTitleBar(ui.TitleBar{Height: 40, Left: 78, Bottom: 40})
	tt.Frame()

	// Open Music Playlist and verify default Demo item is present.
	if err := tt.Click("Playlist"); err != nil {
		t.Fatalf("click Playlist: %v", err)
	}
	tt.Frame()
	if !a.playlistOpen.Peek() {
		t.Fatal("playlist drawer did not open")
	}
	if _, ok := tt.AccessNamed(defaultDemoItem().Title); !ok {
		t.Fatal("missing default demo track in playlist")
	}

	// Verify mutual exclusion between Controls drawer and Playlist drawer.
	if err := tt.Click("Controls"); err != nil {
		t.Fatalf("click Controls: %v", err)
	}
	tt.Frame()
	if !a.drawerOpen.Peek() || a.playlistOpen.Peek() {
		t.Fatalf("expected drawerOpen=true and playlistOpen=false, got %v / %v", a.drawerOpen.Peek(), a.playlistOpen.Peek())
	}
	if err := tt.Click("Playlist"); err != nil {
		t.Fatalf("re-open Playlist: %v", err)
	}
	tt.Frame()
	if a.drawerOpen.Peek() || !a.playlistOpen.Peek() {
		t.Fatalf("expected drawerOpen=false and playlistOpen=true, got %v / %v", a.drawerOpen.Peek(), a.playlistOpen.Peek())
	}

	// Create temp music folder with root + nested WAV, ignored txt, and hidden ._ wav.
	dir := t.TempDir()
	wavA := filepath.Join(dir, "01 Alpha.wav")
	wavB := filepath.Join(dir, "sub", "02 Beta.wav")
	writeTestWAV(t, wavA)
	writeTestWAV(t, wavB)
	writeTestWAV(t, filepath.Join(dir, "._hidden.wav"))
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("ignore"), 0644); err != nil {
		t.Fatalf("write notes.txt: %v", err)
	}

	added, _, err := a.addAudioFolder(dir)
	if err != nil {
		t.Fatalf("addAudioFolder: %v", err)
	}
	if added != 2 {
		t.Fatalf("addAudioFolder added = %d, want 2", added)
	}
	if dup, _, err := a.addAudioFolder(dir); err != nil || dup != 0 {
		t.Fatalf("second addAudioFolder added=%d err=%v, want 0, nil", dup, err)
	}
	tt.Frame()

	scrollInfo, ok := tt.AccessNamed("Playlist scroll")
	if !ok {
		t.Fatal("missing Playlist scroll view")
	}
	alphaBtn, ok := tt.AccessNamed("01 Alpha")
	if !ok {
		t.Fatal("missing 01 Alpha in playlist UI")
	}
	if _, ok := tt.AccessNamed("02 Beta"); !ok {
		t.Fatal("missing 02 Beta in playlist UI")
	}
	if alphaBtn.Bounds.X+alphaBtn.Bounds.W > scrollInfo.Bounds.X+scrollInfo.Bounds.W-10 {
		t.Fatalf("playlist row (%+v) overlaps 10-DIP scrollbar track of %+v", alphaBtn.Bounds, scrollInfo.Bounds)
	}

	// Click 01 Alpha in playlist UI and verify playback switches to local file.
	if err := tt.Click("01 Alpha"); err != nil {
		t.Fatalf("click 01 Alpha: %v", err)
	}
	a.Wait()
	tt.Frame()

	if a.sourceMode.Peek() != "file" {
		t.Fatalf("sourceMode = %q, want file", a.sourceMode.Peek())
	}
	if a.trackTitle.Peek() != "01 Alpha" {
		t.Fatalf("trackTitle = %q, want 01 Alpha", a.trackTitle.Peek())
	}
	if a.activeTrackID.Peek() != cleanAudioPath(wavA) {
		t.Fatalf("activeTrackID = %q, want %q", a.activeTrackID.Peek(), cleanAudioPath(wavA))
	}
	if a.audioCtrl.Mode() != audio.ModeFile {
		t.Fatalf("audioCtrl.Mode() = %q, want file", a.audioCtrl.Mode())
	}

	// Click Demo track in playlist UI and verify playback switches back to Demo,
	// and a stale OnEnd from the previous track cannot bounce back to local file.
	staleSeq := a.loadSeq.Load()
	if err := tt.Click(defaultDemoItem().Title); err != nil {
		t.Fatalf("click Demo in playlist: %v", err)
	}
	a.onTrackEnded(staleSeq)
	tt.Frame()
	if a.sourceMode.Peek() != "demo" || a.activeTrackID.Peek() != demoTrackID {
		t.Fatalf("expected demo mode/track, got mode=%q id=%q", a.sourceMode.Peek(), a.activeTrackID.Peek())
	}

	// Remove 02 Beta and verify it disappears while Demo and 01 Alpha stay.
	if err := tt.Click("Remove 02 Beta"); err != nil {
		t.Fatalf("click Remove 02 Beta: %v", err)
	}
	tt.Frame()
	if _, ok := tt.AccessNamed("02 Beta"); ok {
		t.Fatal("02 Beta still present after removal")
	}
	if _, ok := tt.AccessNamed("01 Alpha"); !ok {
		t.Fatal("01 Alpha missing after removing 02 Beta")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestSeekBarRepaintsWithPlaybackProgress(t *testing.T) {
	a := testApp()
	defer a.Shutdown()

	tt := ui.NewTester(a.view, defaultWinWidth, defaultWinHeight)
	tt.SetTitleBar(ui.TitleBar{Height: 40, Left: 78, Bottom: 40})
	tt.Frame()

	seekInfo, ok := tt.AccessNamed("Seek")
	if !ok {
		t.Fatal("missing Seek bar")
	}

	img := tt.Image()
	scaleX := float32(img.Bounds().Dx()) / defaultWinWidth
	scaleY := float32(img.Bounds().Dy()) / defaultWinHeight
	midX := int((seekInfo.Bounds.X + seekInfo.Bounds.W*0.5) * scaleX)
	midY := int((seekInfo.Bounds.Y + seekInfo.Bounds.H*0.5) * scaleY)
	idleCol := img.RGBAAt(midX, midY)

	// Advance playback position to 75% of Demo (16s -> 12s) and tick a frame.
	a.audioCtrl.Seek(12 * time.Second)
	a.tick(ui.Frame{Delta: time.Second / 60})
	tt.Frame()

	if frac := a.seekFrac.Peek(); frac <= 0.7 || frac >= 0.8 {
		t.Fatalf("seekFrac = %v, want ~0.75", frac)
	}
	imgFilled := tt.Image()
	filledCol := imgFilled.RGBAAt(midX, midY)
	if filledCol == idleCol {
		t.Fatalf("seek bar pixel at 50%% (%d,%d) did not repaint when seekFrac reached 0.75 (remained %+v)", midX, midY, idleCol)
	}

	// Switching/resetting back to start immediately resets seekFrac and repaints back to idle track color.
	a.selectDemo(false)
	tt.Frame()
	if frac := a.seekFrac.Peek(); frac != 0 {
		t.Fatalf("seekFrac after selectDemo(false) = %v, want 0", frac)
	}
	imgReset := tt.Image()
	resetCol := imgReset.RGBAAt(midX, midY)
	if resetCol != idleCol {
		t.Fatalf("seek bar pixel at 50%% (%d,%d) = %+v after reset, want idle %+v", midX, midY, resetCol, idleCol)
	}

	// Clicking the middle of the seek bar seeks audio near 50% of duration.
	tt.ClickAt(ui.Point{X: seekInfo.Bounds.X + seekInfo.Bounds.W*0.5, Y: seekInfo.Bounds.Y + seekInfo.Bounds.H*0.5})
	tt.Frame()
	if frac := a.seekFrac.Peek(); frac <= 0.45 || frac >= 0.55 {
		t.Fatalf("seekFrac after click at 50%% = %v, want ~0.5", frac)
	}
	dur := a.audioCtrl.Duration()
	pos := a.audioCtrl.Position()
	if dur <= 0 || pos < dur*40/100 || pos > dur*60/100 {
		t.Fatalf("audioCtrl.Position() = %v (dur=%v), want ~50%%", pos, dur)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}

func TestPlayOrderToggleAndNextTrackSelection(t *testing.T) {
	// Unit-test nextPlaylistIndex edge cases, sequential wrap-around, repeat-one, and shuffle fairness.
	for _, order := range []string{config.PlayOrderSequential, config.PlayOrderRepeatOne, config.PlayOrderShuffle} {
		if got := nextPlaylistIndex(0, 0, order, func(k int) int { return 0 }); got != -1 {
			t.Fatalf("nextPlaylistIndex(0, 0, %q) = %d, want -1", order, got)
		}
		if got := nextPlaylistIndex(1, 0, order, func(k int) int { return 0 }); got != 0 {
			t.Fatalf("nextPlaylistIndex(1, 0, %q) = %d, want 0", order, got)
		}
	}
	if got := nextPlaylistIndex(3, 2, config.PlayOrderSequential, nil); got != 0 {
		t.Fatalf("sequential wrap nextPlaylistIndex(3, 2) = %d, want 0", got)
	}
	if got := nextPlaylistIndex(3, -1, config.PlayOrderSequential, nil); got != 0 {
		t.Fatalf("out-of-range sequential nextPlaylistIndex(3, -1) = %d, want 0", got)
	}
	if got := nextPlaylistIndex(3, 1, config.PlayOrderRepeatOne, nil); got != 1 {
		t.Fatalf("repeat-one nextPlaylistIndex(3, 1) = %d, want 1", got)
	}
	if got := nextPlaylistIndex(3, -1, config.PlayOrderShuffle, func(k int) int { return 2 }); got != 2 {
		t.Fatalf("out-of-range shuffle nextPlaylistIndex(3, -1) = %d, want 2", got)
	}
	for _, n := range []int{2, 4} {
		for cur := range n {
			seen := make(map[int]bool, n-1)
			for r := range n - 1 {
				got := nextPlaylistIndex(n, cur, config.PlayOrderShuffle, func(int) int { return r })
				if got == cur || got < 0 || got >= n {
					t.Fatalf("nextPlaylistIndex(%d, %d, shuffle, %d) = %d invalid/repeated", n, cur, r, got)
				}
				seen[got] = true
			}
			if len(seen) != n-1 {
				t.Fatalf("nextPlaylistIndex(%d, %d, shuffle) covered %d indices, want %d", n, cur, len(seen), n-1)
			}
		}
	}

	a := testApp()
	defer func() {
		a.Shutdown()
		a.Wait()
	}()

	tt := ui.NewTester(a.view, defaultWinWidth, defaultWinHeight)
	tt.SetTitleBar(ui.TitleBar{Height: 40, Left: 78, Bottom: 40})
	tt.Frame()

	if a.playOrder.Peek() != config.PlayOrderSequential || a.cfg.Audio.PlayOrder != config.PlayOrderSequential {
		t.Fatalf("expected default sequential order, got signal=%q cfg=%q", a.playOrder.Peek(), a.cfg.Audio.PlayOrder)
	}

	// Click Play Order cycles sequential -> repeat-one -> shuffle -> sequential.
	if err := tt.Click("Play Order"); err != nil {
		t.Fatalf("click Play Order to repeat-one: %v", err)
	}
	tt.Frame()
	if a.playOrder.Peek() != config.PlayOrderRepeatOne || a.cfg.Audio.PlayOrder != config.PlayOrderRepeatOne {
		t.Fatalf("expected repeat-one after 1st click, got signal=%q cfg=%q", a.playOrder.Peek(), a.cfg.Audio.PlayOrder)
	}
	if err := tt.Click("Play Order"); err != nil {
		t.Fatalf("click Play Order to shuffle: %v", err)
	}
	tt.Frame()
	if a.playOrder.Peek() != config.PlayOrderShuffle || a.cfg.Audio.PlayOrder != config.PlayOrderShuffle {
		t.Fatalf("expected shuffle after 2nd click, got signal=%q cfg=%q", a.playOrder.Peek(), a.cfg.Audio.PlayOrder)
	}
	if err := tt.Click("Play Order"); err != nil {
		t.Fatalf("click Play Order back to sequential: %v", err)
	}
	tt.Frame()
	if a.playOrder.Peek() != config.PlayOrderSequential || a.cfg.Audio.PlayOrder != config.PlayOrderSequential {
		t.Fatalf("expected sequential after 3rd click, got signal=%q cfg=%q", a.playOrder.Peek(), a.cfg.Audio.PlayOrder)
	}

	// Load two local WAV tracks -> playlist is [Demo, 01 Alpha, 02 Beta].
	dir := t.TempDir()
	wavA := filepath.Join(dir, "01 Alpha.wav")
	wavB := filepath.Join(dir, "02 Beta.wav")
	writeTestWAV(t, wavA)
	writeTestWAV(t, wavB)
	if added, _, err := a.addAudioFolder(dir); err != nil || added != 2 {
		t.Fatalf("addAudioFolder added=%d err=%v, want 2, nil", added, err)
	}
	tt.Frame()

	// Ending Built-in Demo in sequential mode advances to 01 Alpha.
	a.onTrackEnded(a.loadSeq.Load())
	a.Wait()
	tt.Frame()
	if a.activeTrackID.Peek() != cleanAudioPath(wavA) {
		t.Fatalf("Demo onTrackEnded activeTrackID = %q, want %q", a.activeTrackID.Peek(), cleanAudioPath(wavA))
	}

	// Switch to repeat-one: ending 01 Alpha replays 01 Alpha.
	if err := tt.Click("Play Order"); err != nil {
		t.Fatalf("click Play Order to repeat-one: %v", err)
	}
	tt.Frame()
	a.onTrackEnded(a.loadSeq.Load())
	a.Wait()
	tt.Frame()
	if a.activeTrackID.Peek() != cleanAudioPath(wavA) || !a.playing.Peek() {
		t.Fatalf("repeat-one did not replay %q (got id=%q playing=%v)", cleanAudioPath(wavA), a.activeTrackID.Peek(), a.playing.Peek())
	}

	// Return to sequential (repeat-one -> shuffle -> sequential) and verify real EOF auto-advance.
	if err := tt.Click("Play Order"); err != nil {
		t.Fatalf("click Play Order to shuffle: %v", err)
	}
	if err := tt.Click("Play Order"); err != nil {
		t.Fatalf("click Play Order to sequential: %v", err)
	}
	tt.Frame()

	shortDir := t.TempDir()
	shortA := filepath.Join(shortDir, "03 Short A.wav")
	shortB := filepath.Join(shortDir, "04 Short B.wav")
	writeTestWAVFrames(t, shortA, 4000) // ~0.18s at 22050 Hz
	writeTestWAVFrames(t, shortB, 44100)
	if added, _, err := a.addAudioFolder(shortDir); err != nil || added != 2 {
		t.Fatalf("addAudioFolder shortDir added=%d err=%v, want 2, nil", added, err)
	}
	tt.Frame()

	a.loadAudioPath(shortA)
	a.Wait()
	tt.Frame()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.activeTrackID.Peek() == cleanAudioPath(shortB) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	a.Wait()
	tt.Frame()
	if a.activeTrackID.Peek() != cleanAudioPath(shortB) {
		t.Fatalf("real EOF auto-advance did not switch to %q (active=%q mode=%q)",
			cleanAudioPath(shortB), a.activeTrackID.Peek(), a.sourceMode.Peek())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("unexpected untracked signal reads: %v", u)
	}
}
