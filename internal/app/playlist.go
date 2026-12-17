package app

import (
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"sonex/internal/audio"
	"sonex/internal/components/lucide"
	"sonex/internal/config"
	"sonex/internal/visualizer"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const demoTrackID = "demo"

var supportedAudioFilterExts = []string{"wav", "mp3", "flac", "m4a", "mp4", "aac", "ogg", "aiff", "aif"}

// PlaylistItem represents a single entry in the music playlist (the built-in demo or a local file).
type PlaylistItem struct {
	ID       string
	Title    string
	Subtitle string
	Path     string
	IsDemo   bool
}

func isSupportedAudioFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".wav", ".mp3", ".flac", ".m4a", ".mp4", ".aac", ".ogg", ".aiff", ".aif":
		return true
	default:
		return false
	}
}

func cleanAudioPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	clean := filepath.Clean(path)
	if abs, err := filepath.Abs(clean); err == nil {
		return abs
	}
	return clean
}

func defaultDemoItem() PlaylistItem {
	return PlaylistItem{
		ID:       demoTrackID,
		Title:    "Built-in Demo · Neon Topography (120 BPM)",
		Subtitle: "Built-in Synth",
		IsDemo:   true,
	}
}

func playlistItemFromPath(path string) PlaylistItem {
	clean := cleanAudioPath(path)
	ext := filepath.Ext(clean)
	title := strings.TrimSuffix(filepath.Base(clean), ext)
	extLabel := strings.ToUpper(strings.TrimPrefix(ext, "."))
	parent := filepath.Base(filepath.Dir(clean))
	subtitle := extLabel
	if parent != "" && parent != "." && parent != string(filepath.Separator) {
		if extLabel != "" {
			subtitle = parent + " · " + extLabel
		} else {
			subtitle = parent
		}
	}
	return PlaylistItem{
		ID:       clean,
		Title:    title,
		Subtitle: subtitle,
		Path:     clean,
	}
}

// scanAudioFolder recursively discovers supported audio files under root,
// skipping hidden directories and files (such as macOS AppleDouble ._ files).
func scanAudioFolder(root string) ([]string, error) {
	root = cleanAudioPath(root)
	if root == "" {
		return nil, nil
	}
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(name, ".") {
			return nil
		}
		if !d.Type().IsRegular() && d.Type()&fs.ModeSymlink == 0 {
			return nil
		}
		if isSupportedAudioFile(path) {
			files = append(files, cleanAudioPath(path))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool {
		li, lj := strings.ToLower(files[i]), strings.ToLower(files[j])
		if li != lj {
			return li < lj
		}
		return files[i] < files[j]
	})
	return files, nil
}

func buildPlaylistFromPaths(paths []string) []PlaylistItem {
	items := []PlaylistItem{defaultDemoItem()}
	seen := map[string]struct{}{demoTrackID: {}}
	for _, p := range paths {
		clean := cleanAudioPath(p)
		if clean == "" || !isSupportedAudioFile(clean) {
			continue
		}
		if _, exists := seen[clean]; exists {
			continue
		}
		info, err := os.Stat(clean)
		if err != nil || info.IsDir() {
			continue
		}
		seen[clean] = struct{}{}
		items = append(items, playlistItemFromPath(clean))
	}
	return items
}

func (a *App) syncConfigPlaylist(items []PlaylistItem) {
	paths := make([]string, 0, max(0, len(items)-1))
	for _, it := range items {
		if it.IsDemo || it.Path == "" {
			continue
		}
		paths = append(paths, it.Path)
	}
	a.cfg.Audio.Playlist = paths
	a.save()
}

func (a *App) togglePlaylist() {
	next := !a.playlistOpen.Peek()
	if next {
		a.drawerOpen.Set(false)
	}
	a.playlistOpen.Set(next)
}

func (a *App) addAudioPaths(paths []string) (added int, firstPath string) {
	cur := a.playlist.Peek()
	next := make([]PlaylistItem, 0, len(cur)+len(paths))
	seen := make(map[string]struct{}, len(cur)+len(paths))

	hasDemo := false
	for _, it := range cur {
		if it.IsDemo {
			hasDemo = true
		}
		seen[it.ID] = struct{}{}
		next = append(next, it)
	}
	if !hasDemo {
		next = append([]PlaylistItem{defaultDemoItem()}, next...)
		seen[demoTrackID] = struct{}{}
	}

	for _, raw := range paths {
		clean := cleanAudioPath(raw)
		if clean == "" || !isSupportedAudioFile(clean) {
			continue
		}
		if firstPath == "" {
			firstPath = clean
		}
		if _, exists := seen[clean]; exists {
			continue
		}
		seen[clean] = struct{}{}
		next = append(next, playlistItemFromPath(clean))
		added++
	}

	if added > 0 {
		a.playlist.Set(next)
		a.syncConfigPlaylist(next)
	}
	return added, firstPath
}

func (a *App) addAudioFolder(dir string) (added int, firstPath string, err error) {
	files, err := scanAudioFolder(dir)
	if err != nil {
		return 0, "", err
	}
	added, firstPath = a.addAudioPaths(files)
	return added, firstPath, nil
}

func (a *App) removePlaylistItem(id string) {
	if id == "" || id == demoTrackID {
		return
	}
	cur := a.playlist.Peek()
	next := make([]PlaylistItem, 0, len(cur))
	removed := false
	for _, it := range cur {
		if it.ID == id {
			removed = true
			continue
		}
		next = append(next, it)
	}
	if !removed {
		return
	}
	a.playlist.Set(next)
	a.syncConfigPlaylist(next)
	if a.activeTrackID.Peek() == id {
		a.selectDemo(false)
	}
}

func (a *App) clearLocalPlaylist() {
	next := []PlaylistItem{defaultDemoItem()}
	a.playlist.Set(next)
	a.syncConfigPlaylist(next)
	if a.activeTrackID.Peek() != demoTrackID && a.sourceMode.Peek() == string(audio.ModeFile) {
		a.selectDemo(false)
	}
}

func (a *App) playPlaylistItem(item PlaylistItem) {
	if item.IsDemo {
		a.selectDemo(true)
		return
	}
	if a.activeTrackID.Peek() == item.ID && a.sourceMode.Peek() == string(audio.ModeFile) {
		a.audioCtrl.Play()
		a.playing.Set(true)
		return
	}
	a.loadAudioPath(item.Path)
}

func (a *App) replayCurrentTrack() {
	a.loadSeq.Add(1)
	a.audioCtrl.Replay()
	a.syncAudioSignals()
}

func (a *App) onTrackEnded(seq uint64) {
	if a.closed || seq != a.loadSeq.Load() {
		return
	}
	mode := a.sourceMode.Peek()
	if mode != string(audio.ModeFile) && mode != string(audio.ModeDemo) {
		return
	}
	a.playNextTrack()
}

func nextPlayOrder(cur string) string {
	switch cur {
	case config.PlayOrderSequential:
		return config.PlayOrderRepeatOne
	case config.PlayOrderRepeatOne:
		return config.PlayOrderShuffle
	default:
		return config.PlayOrderSequential
	}
}

func (a *App) cyclePlayOrder() {
	next := nextPlayOrder(a.playOrder.Peek())
	a.playOrder.Set(next)
	a.cfg.Audio.PlayOrder = next
	a.save()
}

func nextPlaylistIndex(n, curIdx int, order string, rnd func(int) int) int {
	if n <= 0 {
		return -1
	}
	if order == config.PlayOrderRepeatOne {
		if curIdx >= 0 && curIdx < n {
			return curIdx
		}
		return 0
	}
	if n == 1 {
		return 0
	}
	if curIdx < 0 || curIdx >= n {
		if order == config.PlayOrderShuffle && rnd != nil {
			return rnd(n)
		}
		return 0
	}
	if order != config.PlayOrderShuffle {
		return (curIdx + 1) % n
	}
	pick := 0
	if rnd != nil {
		pick = rnd(n - 1)
	}
	if pick >= curIdx {
		pick++
	}
	return pick
}

func (a *App) playNextTrack() {
	items := a.playlist.Peek()
	cur := a.activeTrackID.Peek()
	curIdx := -1
	for i, it := range items {
		if it.ID == cur {
			curIdx = i
			break
		}
	}
	nextIdx := nextPlaylistIndex(len(items), curIdx, a.playOrder.Peek(), rand.IntN)
	if nextIdx < 0 || nextIdx >= len(items) {
		return
	}
	if nextIdx == curIdx {
		a.replayCurrentTrack()
		return
	}
	a.playPlaylistItem(items[nextIdx])
}

func (a *App) pickAudioFiles() {
	if a.window == nil {
		return
	}
	a.jobs.Add(1)
	go func() {
		defer a.jobs.Done()
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   a.window,
			Title:    "Add Audio Tracks",
			Multiple: true,
			Filters: []mygo.FileFilter{
				{Name: "Audio Files", Extensions: supportedAudioFilterExts},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.post(func() {
			added, _ := a.addAudioPaths(paths)
			switch added {
			case 0:
				a.statusMsg.Set("Already in playlist")
			case 1:
				a.statusMsg.Set("Added 1 track")
			default:
				a.statusMsg.Set(fmt.Sprintf("Added %d tracks", added))
			}
		})
	}()
}

func (a *App) pickAudioFolder() {
	if a.window == nil {
		return
	}
	a.jobs.Add(1)
	go func() {
		defer a.jobs.Done()
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    a.window,
			Title:     "Load Music Folder",
			Directory: true,
			Multiple:  true,
		})
		if err != nil || len(dirs) == 0 {
			return
		}
		var allFiles []string
		for _, dir := range dirs {
			files, serr := scanAudioFolder(dir)
			if serr != nil {
				continue
			}
			allFiles = append(allFiles, files...)
		}
		folderLabel := filepath.Base(cleanAudioPath(dirs[0]))
		a.post(func() {
			if len(allFiles) == 0 {
				a.statusMsg.Set("No supported audio files found")
				return
			}
			added, _ := a.addAudioPaths(allFiles)
			switch {
			case added == 0:
				a.statusMsg.Set("All folder tracks already in playlist")
			case len(dirs) == 1 && folderLabel != "":
				a.statusMsg.Set(fmt.Sprintf("Added %d tracks from %s", added, folderLabel))
			default:
				a.statusMsg.Set(fmt.Sprintf("Added %d tracks from folders", added))
			}
		})
	}()
}

func (a *App) playlistDrawer(bar ui.Reader[ui.TitleBar]) {
	ui.Column().
		OnPointer(func(ui.PointerEvent) {}).
		Style(s.Dynamic(func() s.Attr {
			hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
			topPad := max(48, bar.Get().Bottom+8)
			return s.Of(
				s.Position(s.Absolute), s.Top(topPad), s.Right(14), s.Bottom(86), s.Width(356),
				s.Radius(14), s.Padding(12), s.Gap(10),
				s.Background(hp.SurfaceStrong), s.BorderWidth(1), s.BorderColor(hp.Border),
				s.Cursor(s.CursorDefault),
			)
		})).
		Children(func() {
			// Drawer Header
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween))).Children(func() {
				ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6))).Children(func() {
					ui.Text("Music Playlist").Style(s.Dynamic(func() s.Attr {
						hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
						return s.Of(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(hp.Text))
					}))
					ui.Text(func() string {
						return fmt.Sprintf("%d", len(a.playlist.Get()))
					}).Style(s.Dynamic(func() s.Attr {
						hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
						return s.Of(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(hp.Muted))
					}))
				})
				ui.ButtonBase().Label("Close playlist").OnClick(func() { a.playlistOpen.Set(false) }).
					Style(s.Of(s.Width(24), s.Height(24), s.Radius(6), s.Align(s.Center), s.Justify(s.Center))).
					Children(func() {
						ui.Icon(lucide.IconX).Style(s.Of(s.FontSize(14), s.TextColor(s.Palette.TextMuted)))
					})
			})

			// Add Files / Add Folder / Clear actions
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true))).Children(func() {
				ui.Button("Add Files…").OnClick(a.pickAudioFiles)
				ui.Button("Add Folder…").OnClick(a.pickAudioFolder)
				ui.Show(func() bool { return len(a.playlist.Get()) > 1 }, func() {
					ui.Button("Clear").OnClick(a.clearLocalPlaylist)
				})
			})

			// Scrollable Track List
			ui.ScrollView().
				Label("Playlist scroll").
				ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 10, ThumbWidth: 4}).
				Style(s.Of(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(0, 14, 0, 0))).
				Children(func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Padding(2, 2))).Children(func() {
						ui.For(a.playlist, func(item PlaylistItem) string { return item.ID }, func(item PlaylistItem) {
							a.playlistRow(item)
						})
					})
				})
		})
}

func (a *App) playlistRow(item PlaylistItem) {
	ui.Row().
		Style(s.Dynamic(func() s.Attr {
			hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
			active := a.activeTrackID.Get() == item.ID
			bg := hp.Surface
			border := hp.Border
			if active {
				bg = hp.Accent.Alpha(0.18)
				border = hp.Accent.Alpha(0.60)
			}
			return s.Of(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4),
				s.Radius(10), s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
			)
		})).
		Children(func() {
			ui.ButtonBase().
				Label(item.Title).
				Tooltip(item.Title).
				OnClick(func() { a.playPlaylistItem(item) }).
				Style(s.Of(
					s.Grow(1), s.MinWidth(0),
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8),
					s.Padding(8, 10), s.Cursor(s.CursorPointer),
				)).
				Children(func() {
					ui.Icon(func() *ui.SVG {
						if a.activeTrackID.Get() == item.ID {
							if a.playing.Get() {
								return lucide.IconVolume2
							}
							return lucide.IconPlay
						}
						if item.IsDemo {
							return lucide.IconSparkles
						}
						return lucide.IconMusic
					}).Style(s.Dynamic(func() s.Attr {
						hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
						col := hp.Muted
						if a.activeTrackID.Get() == item.ID {
							col = hp.Accent
						}
						return s.Of(s.FontSize(14), s.TextColor(col), s.NoShrink(true))
					}))

					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
						ui.Text(item.Title).Style(s.Dynamic(func() s.Attr {
							hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
							weight := s.Medium
							if a.activeTrackID.Get() == item.ID {
								weight = s.Semibold
							}
							return s.Of(s.FontSize(12), s.FontWeight(weight), s.TextColor(hp.Text), s.SingleLine(true))
						}))
						ui.Text(item.Subtitle).Style(s.Dynamic(func() s.Attr {
							hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
							return s.Of(s.FontSize(10), s.TextColor(hp.Muted), s.SingleLine(true))
						}))
					})
				})

			if !item.IsDemo {
				ui.ButtonBase().
					Label("Remove " + item.Title).
					Tooltip("Remove from playlist").
					OnClick(func() { a.removePlaylistItem(item.ID) }).
					Style(s.Of(
						s.Width(24), s.Height(24), s.Radius(6), s.Margin(0, 6, 0, 0),
						s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
						s.Cursor(s.CursorPointer),
					)).
					Children(func() {
						ui.Icon(lucide.IconX).Style(s.Dynamic(func() s.Attr {
							hp := resolveHUDPalette(visualizer.ThemeByID(a.activeThemeID.Get()))
							return s.Of(s.FontSize(12), s.TextColor(hp.Muted))
						}))
					})
			}
		})
}
