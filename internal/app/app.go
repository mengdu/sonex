package app

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"sonex/internal/audio"
	"sonex/internal/config"
	"sonex/internal/logger"
	"sonex/internal/visualizer"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	defaultWinWidth  = 1280
	defaultWinHeight = 800
	minWinWidth      = 860
	minWinHeight     = 560
)

type App struct {
	cfg       *config.Config
	cfgPath   string
	saveQueue chan config.Config
	saveDone  chan struct{}
	closed    bool
	jobs      sync.WaitGroup

	window    *mygo.Window
	uiCtx     *ui.Context
	audioCtrl *audio.Controller
	audioEng  *audio.Engine
	renderer  *visualizer.Renderer

	canvasEl ui.Element
	lyricsEl ui.Element
	frame    *ui.FrameLoop

	// Reactive UI signals
	drawerOpen    *ui.Signal[bool]
	drawerTab     *ui.Signal[int]
	playlistOpen  *ui.Signal[bool]
	playlist      *ui.Signal[[]PlaylistItem]
	playOrder     *ui.Signal[string]
	activeTrackID *ui.Signal[string]
	sourceMode    *ui.Signal[string]
	playing       *ui.Signal[bool]
	muted         *ui.Signal[bool]
	trackTitle    *ui.Signal[string]
	timeText      *ui.Signal[string]
	seekFrac      *ui.Signal[float64]
	statusMsg     *ui.Signal[string]
	activeThemeID *ui.Signal[string]
	adaptiveAlbum *ui.Signal[bool]
	dayNight      *ui.Signal[string]
	autoRotate    *ui.Signal[bool]
	rotateSeconds *ui.Signal[float64]

	// Ground EQ signals
	eqBands       [8]*ui.Signal[float64]
	eqEnabled     [8]*ui.Signal[bool]
	motionSpeed   *ui.Signal[float64]
	amplitude     *ui.Signal[float64]
	density       *ui.Signal[float64]
	rotSpeed      *ui.Signal[float64]
	blocksEnabled *ui.Signal[bool]
	blocksInten   *ui.Signal[float64]
	blocksCount   *ui.Signal[float64]
	blocksSpeed   *ui.Signal[float64]

	// Optical & Camera signals
	opticalOn    *ui.Signal[bool]
	fov          *ui.Signal[float64]
	topBlur      *ui.Signal[float64]
	topSize      *ui.Signal[float64]
	bottomBlur   *ui.Signal[float64]
	bottomSize   *ui.Signal[float64]
	edgeSoftness *ui.Signal[float64]
	dispersion   *ui.Signal[float64]
	dispZone     *ui.Signal[float64]
	vignette     *ui.Signal[float64]
	grain        *ui.Signal[float64]
	quickTilt    *ui.Signal[float64]
	camYaw       *ui.Signal[float64]
	camPitch     *ui.Signal[float64]
	camDist      *ui.Signal[float64]

	// Audio & Focus signals
	volume        *ui.Signal[float64]
	beatSens      *ui.Signal[float64]
	lyricsVisible *ui.Signal[bool]
	lyricsSize    *ui.Signal[float64]
	karaokeOn     *ui.Signal[bool]
	showClock     *ui.Signal[bool]
	pomoRunning   *ui.Signal[bool]
	pomoRemaining *ui.Signal[float64] // seconds
	clockText     *ui.Signal[string]
	pomoText      *ui.Signal[string]
	activeLyric   *ui.Signal[string]
	activeTrans   *ui.Signal[string]
	lyricProgress *ui.Signal[float32]

	// Pointer & tick runtime state
	pcmScratch     []float32
	seeking        bool
	preMuteVol     float64
	lastRotateTime time.Time
	pointerDown    bool
	pointerMoved   bool
	downTime       time.Time
	downX, downY   float32
	lastX, lastY   float32
	lastMoveTime   time.Time
	loadSeq        atomic.Uint64
}

func New() *App {
	cfg := config.DefaultConfig()
	return newWithConfig(cfg)
}

func newWithConfig(cfg *config.Config) *App {
	cfg.Normalize()
	a := &App{
		cfg:        cfg,
		audioCtrl:  audio.NewController(),
		audioEng:   audio.NewEngine(),
		renderer:   visualizer.NewRenderer(cfg),
		pcmScratch: make([]float32, audio.FFTSize),
		preMuteVol: cfg.Audio.Volume,

		drawerOpen:    ui.NewSignal(false),
		drawerTab:     ui.NewSignal(0),
		playlistOpen:  ui.NewSignal(false),
		playlist:      ui.NewSignalFunc(buildPlaylistFromPaths(cfg.Audio.Playlist), slices.Equal),
		playOrder:     ui.NewSignal(cfg.Audio.PlayOrder),
		activeTrackID: ui.NewSignal(demoTrackID),
		sourceMode:    ui.NewSignal(cfg.Audio.SourceMode),
		playing:       ui.NewSignal(false),
		muted:         ui.NewSignal(false),
		trackTitle:    ui.NewSignal("Built-in Demo · Neon Topography (120 BPM)"),
		timeText:      ui.NewSignal("00:00 / 00:16"),
		seekFrac:      ui.NewSignal(0.0),
		statusMsg:     ui.NewSignal(""),
		activeThemeID: ui.NewSignal(cfg.Theme.ActiveID),
		adaptiveAlbum: ui.NewSignal(cfg.Theme.AdaptiveAlbum),
		dayNight:      ui.NewSignal(cfg.Theme.DayNight),
		autoRotate:    ui.NewSignal(cfg.Theme.AutoRotate),
		rotateSeconds: ui.NewSignal(float64(cfg.Theme.RotateSeconds)),

		motionSpeed:   ui.NewSignal(cfg.GroundEQ.MotionSpeed),
		amplitude:     ui.NewSignal(cfg.GroundEQ.Amplitude),
		density:       ui.NewSignal(cfg.GroundEQ.TerrainDensity),
		rotSpeed:      ui.NewSignal(cfg.GroundEQ.RotationSpeed),
		blocksEnabled: ui.NewSignal(cfg.GroundEQ.FloatingBlocksEnabled),
		blocksInten:   ui.NewSignal(cfg.GroundEQ.FloatingBlockIntensity),
		blocksCount:   ui.NewSignal(float64(cfg.GroundEQ.FloatingBlockCount)),
		blocksSpeed:   ui.NewSignal(cfg.GroundEQ.FloatingBlockSpeed),

		opticalOn:    ui.NewSignal(cfg.Optical.Enabled),
		fov:          ui.NewSignal(cfg.Optical.FOV),
		topBlur:      ui.NewSignal(cfg.Optical.TopBlur),
		topSize:      ui.NewSignal(cfg.Optical.TopSize),
		bottomBlur:   ui.NewSignal(cfg.Optical.BottomBlur),
		bottomSize:   ui.NewSignal(cfg.Optical.BottomSize),
		edgeSoftness: ui.NewSignal(cfg.Optical.EdgeSoftness),
		dispersion:   ui.NewSignal(cfg.Optical.Dispersion),
		dispZone:     ui.NewSignal(cfg.Optical.DispersionZone),
		vignette:     ui.NewSignal(cfg.Optical.Vignette),
		grain:        ui.NewSignal(cfg.Optical.Grain),
		quickTilt:    ui.NewSignal(deriveQuickTilt(cfg.Optical)),
		camYaw:       ui.NewSignal(cfg.Camera.Yaw),
		camPitch:     ui.NewSignal(cfg.Camera.Pitch),
		camDist:      ui.NewSignal(cfg.Camera.Distance),

		volume:        ui.NewSignal(cfg.Audio.Volume),
		beatSens:      ui.NewSignal(cfg.Audio.BeatSensitivity),
		lyricsVisible: ui.NewSignal(cfg.Lyrics.Visible),
		lyricsSize:    ui.NewSignal(cfg.Lyrics.FontSize),
		karaokeOn:     ui.NewSignal(cfg.Lyrics.KaraokeEnabled),
		showClock:     ui.NewSignal(cfg.Focus.ShowClock),
		pomoRunning:   ui.NewSignal(false),
		pomoRemaining: ui.NewSignal(float64(cfg.Focus.PomodoroMinutes * 60)),
		clockText:     ui.NewSignal(time.Now().Format("15:04")),
		pomoText:      ui.NewSignal(visualizer.FormatDuration(time.Duration(cfg.Focus.PomodoroMinutes) * time.Minute)),
		activeLyric:   ui.NewSignal(""),
		activeTrans:   ui.NewSignal(""),
		lyricProgress: ui.NewSignal(float32(0)),
	}
	for i := range 8 {
		a.eqBands[i] = ui.NewSignal(cfg.GroundEQ.Bands[i])
		a.eqEnabled[i] = ui.NewSignal(cfg.GroundEQ.EnabledBands[i])
	}
	a.audioEng.SetBeatSensitivity(cfg.Audio.BeatSensitivity)
	a.audioEng.OnTrigger = func(ev audio.TriggerEvent) {
		switch ev.Action {
		case "Meteor":
			a.renderer.Entities.AddMeteor(ev.Strength, a.renderer.Elapsed)
		case "Snare":
			a.renderer.Entities.SpawnTriggerRipple("Snare", ev.Strength, true, a.renderer.Elapsed)
		default:
			a.renderer.Entities.SpawnTriggerRipple("Kick", ev.Strength, false, a.renderer.Elapsed)
		}
	}
	a.audioCtrl.OnEnd = func() {
		seq := a.loadSeq.Load()
		a.post(func() {
			a.onTrackEnded(seq)
		})
	}
	return a
}

func deriveQuickTilt(opt config.OpticalConfig) float64 {
	if !opt.Enabled {
		return 0
	}
	v := ((45.0 - opt.FOV) / 21.0) * 100.0
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func getHomeDir(isDev bool) (string, error) {
	var dir string
	if isDev {
		dir = filepath.Join("tmp", ".sonex")
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".sonex")
	}
	return dir, os.MkdirAll(dir, 0700)
}

func (a *App) initStorage(isDev bool) error {
	dir, err := getHomeDir(isDev)
	if err != nil {
		return err
	}
	if err := logger.Init(filepath.Join(dir, "run.log"), isDev); err != nil {
		return err
	}
	a.cfgPath = filepath.Join(dir, "config.yml")
	loaded, err := config.Load(a.cfgPath)
	if err != nil {
		slog.Warn("failed to load config, using defaults", "err", err)
	} else {
		a.applyLoadedConfig(loaded)
	}

	a.saveQueue = make(chan config.Config, 1)
	a.saveDone = make(chan struct{})
	go func() {
		defer close(a.saveDone)
		for cfg := range a.saveQueue {
			if err := config.Save(a.cfgPath, &cfg); err != nil {
				slog.Error("save config failed", "err", err)
			}
		}
	}()
	return nil
}

func (a *App) applyLoadedConfig(cfg *config.Config) {
	cfg.Normalize()
	a.cfg = cfg
	a.renderer = visualizer.NewRenderer(cfg)
	a.activeThemeID.Set(cfg.Theme.ActiveID)
	a.adaptiveAlbum.Set(cfg.Theme.AdaptiveAlbum)
	a.dayNight.Set(cfg.Theme.DayNight)
	a.autoRotate.Set(cfg.Theme.AutoRotate)
	a.rotateSeconds.Set(float64(cfg.Theme.RotateSeconds))
	for i := range 8 {
		a.eqBands[i].Set(cfg.GroundEQ.Bands[i])
		a.eqEnabled[i].Set(cfg.GroundEQ.EnabledBands[i])
	}
	a.motionSpeed.Set(cfg.GroundEQ.MotionSpeed)
	a.amplitude.Set(cfg.GroundEQ.Amplitude)
	a.density.Set(cfg.GroundEQ.TerrainDensity)
	a.rotSpeed.Set(cfg.GroundEQ.RotationSpeed)
	a.blocksEnabled.Set(cfg.GroundEQ.FloatingBlocksEnabled)
	a.blocksInten.Set(cfg.GroundEQ.FloatingBlockIntensity)
	a.blocksCount.Set(float64(cfg.GroundEQ.FloatingBlockCount))
	a.blocksSpeed.Set(cfg.GroundEQ.FloatingBlockSpeed)
	a.opticalOn.Set(cfg.Optical.Enabled)
	a.fov.Set(cfg.Optical.FOV)
	a.topBlur.Set(cfg.Optical.TopBlur)
	a.topSize.Set(cfg.Optical.TopSize)
	a.bottomBlur.Set(cfg.Optical.BottomBlur)
	a.bottomSize.Set(cfg.Optical.BottomSize)
	a.edgeSoftness.Set(cfg.Optical.EdgeSoftness)
	a.dispersion.Set(cfg.Optical.Dispersion)
	a.dispZone.Set(cfg.Optical.DispersionZone)
	a.vignette.Set(cfg.Optical.Vignette)
	a.grain.Set(cfg.Optical.Grain)
	a.quickTilt.Set(deriveQuickTilt(cfg.Optical))
	a.camYaw.Set(cfg.Camera.Yaw)
	a.camPitch.Set(cfg.Camera.Pitch)
	a.camDist.Set(cfg.Camera.Distance)
	a.volume.Set(cfg.Audio.Volume)
	a.beatSens.Set(cfg.Audio.BeatSensitivity)
	a.lyricsVisible.Set(cfg.Lyrics.Visible)
	a.lyricsSize.Set(cfg.Lyrics.FontSize)
	a.karaokeOn.Set(cfg.Lyrics.KaraokeEnabled)
	a.showClock.Set(cfg.Focus.ShowClock)
	a.audioEng.SetBeatSensitivity(cfg.Audio.BeatSensitivity)
	a.audioCtrl.SetVolume(cfg.Audio.Volume)
	a.playOrder.Set(cfg.Audio.PlayOrder)
	a.playlist.Set(buildPlaylistFromPaths(cfg.Audio.Playlist))
}

func (a *App) save() {
	if a.saveQueue == nil || a.cfg == nil {
		return
	}
	copyCfg := *a.cfg
	copyCfg.Audio.Playlist = append([]string(nil), a.cfg.Audio.Playlist...)
	select {
	case a.saveQueue <- copyCfg:
	default:
		select {
		case <-a.saveQueue:
		default:
		}
		a.saveQueue <- copyCfg
	}
}

func (a *App) Start() error {
	if err := a.initStorage(mygo.IsDev()); err != nil {
		return err
	}
	a.setApplicationMenu()

	// Preload built-in Demo ready to play on first click/Space.
	a.audioCtrl.StartDemo(false)
	a.audioCtrl.SetVolume(a.cfg.Audio.Volume)
	a.syncAudioSignals()

	a.window = mygo.NewWindow(mygo.WindowOptions{
		Title:                "Sonex",
		Width:                defaultWinWidth,
		Height:               defaultWinHeight,
		MinWidth:             minWinWidth,
		MinHeight:            minWinHeight,
		TitleBarStyle:        mygo.TitleBarHidden,
		TitleBarHeight:       40,
		TrafficLightPosition: &mygo.Point{X: 14, Y: 13},
		StateKey:             "sonex-main",
		Content:              ui.View(a.view),
	})
	// Keep active window appearance on macOS so traffic lights stay visible when unfocused.
	a.window.SetActiveAppearance(true)

	a.window.OnFileDrop(func(ev *mygo.FileDropEvent) {
		a.handleDroppedFiles(ev.Paths)
	})
	a.window.OnClosed(a.Shutdown)
	a.window.Show()
	return nil
}

func (a *App) Shutdown() {
	if a.closed {
		return
	}
	a.closed = true
	a.loadSeq.Add(1)
	if a.frame != nil {
		a.frame.Stop()
	}
	a.audioCtrl.Close()
	if a.saveQueue != nil {
		close(a.saveQueue)
	}
	logger.Close()
}

func (a *App) Wait() {
	a.jobs.Wait()
	if a.saveDone != nil {
		<-a.saveDone
	}
}

func (a *App) post(fn func()) {
	if a.uiCtx != nil {
		a.uiCtx.Post(fn)
	} else {
		fn()
	}
}

func (a *App) syncAudioSignals() {
	mode := a.audioCtrl.Mode()
	a.seeking = false
	a.sourceMode.Set(string(mode))
	a.trackTitle.Set(a.audioCtrl.TrackTitle())
	a.playing.Set(a.audioCtrl.Playing())
	if mode == audio.ModeDemo || mode == audio.ModeFile {
		pos := a.audioCtrl.Position()
		dur := a.audioCtrl.Duration()
		a.timeText.Set(visualizer.FormatDuration(pos) + " / " + visualizer.FormatDuration(dur))
		if dur > 0 {
			a.seekFrac.Set(min(1.0, max(0.0, pos.Seconds()/dur.Seconds())))
		} else {
			a.seekFrac.Set(0)
		}
	} else {
		a.timeText.Set("LIVE")
		a.seekFrac.Set(0)
	}
	a.statusMsg.Set("")
}

func (a *App) selectDemo(autoPlay bool) {
	a.loadSeq.Add(1)
	a.audioCtrl.StartDemo(autoPlay)
	a.cfg.Audio.SourceMode = "demo"
	a.activeTrackID.Set(demoTrackID)
	a.syncAudioSignals()
	a.save()
}

func (a *App) selectCapture(systemAudio bool) {
	seq := a.loadSeq.Add(1)
	a.jobs.Add(1)
	go func() {
		defer a.jobs.Done()
		err := a.audioCtrl.StartCapture(systemAudio)
		a.post(func() {
			if seq != a.loadSeq.Load() {
				return
			}
			if err != nil {
				a.statusMsg.Set("Audio capture failed: " + err.Error())
				return
			}
			if systemAudio {
				a.cfg.Audio.SourceMode = "system"
			} else {
				a.cfg.Audio.SourceMode = "mic"
			}
			a.activeTrackID.Set("")
			a.syncAudioSignals()
			a.save()
		})
	}()
}

func (a *App) togglePlay() {
	a.audioCtrl.TogglePlay()
	a.playing.Set(a.audioCtrl.Playing())
}

func (a *App) toggleMute() {
	if a.muted.Peek() {
		vol := a.preMuteVol
		if vol <= 0.01 {
			vol = 0.85
		}
		a.muted.Set(false)
		a.volume.Set(vol)
	} else {
		a.preMuteVol = a.volume.Peek()
		a.muted.Set(true)
		a.volume.Set(0)
	}
}

func (a *App) toggleDrawer(tab int) {
	if tab >= 0 {
		if a.drawerOpen.Peek() && a.drawerTab.Peek() == tab {
			a.drawerOpen.Set(false)
			return
		}
		a.playlistOpen.Set(false)
		a.drawerTab.Set(tab)
		a.drawerOpen.Set(true)
		return
	}
	next := !a.drawerOpen.Peek()
	if next {
		a.playlistOpen.Set(false)
	}
	a.drawerOpen.Set(next)
}

func (a *App) resetCamera() {
	def := config.DefaultCamera()
	a.cfg.Camera = def
	a.renderer.Camera.StartGlide(def)
	a.camYaw.Set(def.Yaw)
	a.camPitch.Set(def.Pitch)
	a.camDist.Set(def.Distance)
	a.save()
}

func (a *App) resetGroundEQ() {
	def := config.DefaultGroundEQ()
	a.cfg.GroundEQ = def
	for i := range 8 {
		a.eqBands[i].Set(def.Bands[i])
		a.eqEnabled[i].Set(def.EnabledBands[i])
	}
	a.motionSpeed.Set(def.MotionSpeed)
	a.amplitude.Set(def.Amplitude)
	a.density.Set(def.TerrainDensity)
	a.rotSpeed.Set(def.RotationSpeed)
	a.blocksEnabled.Set(def.FloatingBlocksEnabled)
	a.blocksInten.Set(def.FloatingBlockIntensity)
	a.blocksCount.Set(float64(def.FloatingBlockCount))
	a.blocksSpeed.Set(def.FloatingBlockSpeed)
	a.save()
}

func (a *App) loadAudioPath(path string) {
	clean := cleanAudioPath(path)
	if clean == "" {
		return
	}
	a.addAudioPaths([]string{clean})
	seq := a.loadSeq.Add(1)
	a.jobs.Add(1)
	go func() {
		defer a.jobs.Done()
		err := a.audioCtrl.LoadFile(clean, true)
		a.post(func() {
			if seq != a.loadSeq.Load() {
				return
			}
			if err != nil {
				a.statusMsg.Set("Open failed: " + err.Error())
				return
			}
			a.cfg.Audio.SourceMode = "file"
			a.activeTrackID.Set(clean)
			a.syncAudioSignals()
			a.save()
		})
	}()
}

func (a *App) loadLyricsPath(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		a.statusMsg.Set("Read LRC failed: " + err.Error())
		return
	}
	a.audioCtrl.SetLyricsLRC(string(data))
	a.statusMsg.Set("Loaded lyrics: " + filepath.Base(path))
}

func (a *App) loadCoverPath(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		a.statusMsg.Set("Read cover failed: " + err.Error())
		return
	}
	bm, err := ui.DecodeBitmap(data)
	if err != nil {
		a.statusMsg.Set("Decode cover failed: " + err.Error())
		return
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err == nil {
		a.renderer.CoverPalette = visualizer.ExtractAlbumPalette(img)
	}
	a.renderer.CoverBitmap = bm
	a.statusMsg.Set("Loaded cover: " + filepath.Base(path))
}

func (a *App) handleDroppedFiles(paths []string) {
	var audioPaths []string
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			if files, serr := scanAudioFolder(p); serr == nil {
				audioPaths = append(audioPaths, files...)
			}
			continue
		}
		ext := strings.ToLower(filepath.Ext(p))
		switch ext {
		case ".wav", ".mp3", ".flac", ".m4a", ".mp4", ".aac", ".ogg", ".aiff", ".aif":
			audioPaths = append(audioPaths, p)
		case ".lrc":
			a.loadLyricsPath(p)
		case ".png", ".jpg", ".jpeg", ".gif":
			a.loadCoverPath(p)
		}
	}
	if len(audioPaths) > 0 {
		_, first := a.addAudioPaths(audioPaths)
		if first != "" {
			a.loadAudioPath(first)
		}
	}
}

func (a *App) pickAudioFile() {
	if a.window == nil {
		return
	}
	a.jobs.Add(1)
	go func() {
		defer a.jobs.Done()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   a.window,
			Title:    "Open Audio Track",
			Multiple: true,
			Filters: []mygo.FileFilter{
				{Name: "Audio Files", Extensions: supportedAudioFilterExts},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.post(func() {
			_, first := a.addAudioPaths(paths)
			if first != "" {
				a.loadAudioPath(first)
			}
		})
	}()
}

func (a *App) pickLyricsFile() {
	if a.window == nil {
		return
	}
	a.jobs.Add(1)
	go func() {
		defer a.jobs.Done()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  a.window,
			Title:   "Load LRC Lyrics",
			Filters: []mygo.FileFilter{{Name: "LRC Lyrics", Extensions: []string{"lrc"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.post(func() { a.loadLyricsPath(paths[0]) })
	}()
}

func (a *App) pickCoverFile() {
	if a.window == nil {
		return
	}
	a.jobs.Add(1)
	go func() {
		defer a.jobs.Done()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  a.window,
			Title:   "Load Album Cover Art",
			Filters: []mygo.FileFilter{{Name: "Images", Extensions: []string{"png", "jpg", "jpeg", "gif"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.post(func() { a.loadCoverPath(paths[0]) })
	}()
}
