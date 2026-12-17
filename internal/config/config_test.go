package config

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestLoadMissingReturnsDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.yml"))
	if err != nil {
		t.Fatalf("Load missing: %v", err)
	}
	if cfg.Theme.ActiveID != "nocturnal" {
		t.Fatalf("ActiveID = %q, want nocturnal", cfg.Theme.ActiveID)
	}
	if cfg.Camera.Distance != 105.5 {
		t.Fatalf("Camera.Distance = %v, want 105.5", cfg.Camera.Distance)
	}
	if cfg.GroundEQ.GridSize() < 96 || cfg.GroundEQ.GridSize() > 224 {
		t.Fatalf("GridSize out of bounds: %d", cfg.GroundEQ.GridSize())
	}
	if cfg.Audio.PlayOrder != "sequential" {
		t.Fatalf("PlayOrder = %q, want sequential", cfg.Audio.PlayOrder)
	}
}

func TestNormalizeClampsValues(t *testing.T) {
	musicDir := t.TempDir()
	firstTrack := filepath.Join(musicDir, "a.mp3")
	secondTrack := filepath.Join(musicDir, "b.flac")
	cfg := DefaultConfig()
	cfg.GroundEQ.Bands[0] = 250
	cfg.GroundEQ.Bands[1] = -10
	cfg.GroundEQ.FloatingBlockMinSize = 60
	cfg.GroundEQ.FloatingBlockMaxSize = 10
	cfg.Optical.FOV = 999
	cfg.Camera.Pitch = 1
	cfg.Camera.Distance = 500
	cfg.Audio.Volume = 5
	cfg.Audio.SourceMode = "invalid"
	cfg.Audio.PlayOrder = "invalid"
	// Keep the parent traversal in the input so Normalize cleans it on every OS.
	cfg.Audio.Playlist = []string{"", " " + musicDir + "/a/../a.mp3 ", firstTrack, secondTrack}

	cfg.Normalize()

	if cfg.GroundEQ.Bands[0] != 100 || cfg.GroundEQ.Bands[1] != 0 {
		t.Fatalf("Bands not clamped: %v", cfg.GroundEQ.Bands)
	}
	if cfg.GroundEQ.FloatingBlockMaxSize != 60 {
		t.Fatalf("FloatingBlockMaxSize = %v, want >= MinSize (60)", cfg.GroundEQ.FloatingBlockMaxSize)
	}
	if cfg.Optical.FOV != 55 {
		t.Fatalf("FOV = %v, want 55", cfg.Optical.FOV)
	}
	if cfg.Camera.Pitch != 5 || cfg.Camera.Distance != 220 {
		t.Fatalf("Camera not clamped: %+v", cfg.Camera)
	}
	if cfg.Audio.Volume != 1 || cfg.Audio.SourceMode != "demo" || cfg.Audio.PlayOrder != PlayOrderSequential {
		t.Fatalf("Audio not normalized: %+v", cfg.Audio)
	}
	cfg.Audio.PlayOrder = PlayOrderRepeatOne
	cfg.Normalize()
	if cfg.Audio.PlayOrder != PlayOrderRepeatOne {
		t.Fatalf("RepeatOne PlayOrder lost on Normalize: %q", cfg.Audio.PlayOrder)
	}
	if want := []string{firstTrack, secondTrack}; !slices.Equal(cfg.Audio.Playlist, want) {
		t.Fatalf("Playlist = %q, want %q after normalization and deduplication", cfg.Audio.Playlist, want)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	cfg := DefaultConfig()
	cfg.Theme.ActiveID = "neon-tokyo"
	cfg.Theme.AutoRotate = true
	cfg.GroundEQ.Amplitude = 74
	cfg.Optical.Dispersion = 80
	cfg.Focus.ShowClock = true
	cfg.Audio.PlayOrder = "shuffle"
	cfg.Audio.Playlist = []string{filepath.Join(dir, "music", "one.mp3"), filepath.Join(dir, "music", "two.flac")}

	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Theme.ActiveID != "neon-tokyo" || !loaded.Theme.AutoRotate {
		t.Fatalf("Theme mismatch: %+v", loaded.Theme)
	}
	if loaded.GroundEQ.Amplitude != 74 || loaded.Optical.Dispersion != 80 || !loaded.Focus.ShowClock {
		t.Fatalf("Loaded values mismatch: %+v", loaded)
	}
	if !slices.Equal(loaded.Audio.Playlist, cfg.Audio.Playlist) {
		t.Fatalf("Loaded playlist = %q, want %q", loaded.Audio.Playlist, cfg.Audio.Playlist)
	}
	if loaded.Audio.PlayOrder != "shuffle" {
		t.Fatalf("Loaded PlayOrder = %q, want shuffle", loaded.Audio.PlayOrder)
	}

	cfg.Audio.PlayOrder = PlayOrderRepeatOne
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save repeat-one: %v", err)
	}
	loadedRepeat, err := Load(path)
	if err != nil {
		t.Fatalf("Load repeat-one: %v", err)
	}
	if loadedRepeat.Audio.PlayOrder != PlayOrderRepeatOne {
		t.Fatalf("Loaded PlayOrder = %q, want %q", loadedRepeat.Audio.PlayOrder, PlayOrderRepeatOne)
	}
}
