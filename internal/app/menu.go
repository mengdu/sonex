package app

import (
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
)

func (a *App) setApplicationMenu() {
	about := &mygo.MenuItem{Label: "About Sonex", Click: func(*mygo.MenuItem, *mygo.Window) { a.showAbout() }}
	if runtime.GOOS == "darwin" {
		about = &mygo.MenuItem{Role: mygo.RoleAbout}
	}
	appItems := []*mygo.MenuItem{about, updater.MenuItem(), mygo.Separator()}
	if runtime.GOOS == "darwin" {
		appItems = append(appItems,
			&mygo.MenuItem{Role: mygo.RoleServices, Submenu: []*mygo.MenuItem{}},
			mygo.Separator(),
			&mygo.MenuItem{Role: mygo.RoleHide},
			&mygo.MenuItem{Role: mygo.RoleHideOthers},
			&mygo.MenuItem{Role: mygo.RoleUnhide},
			mygo.Separator(),
		)
	}
	appItems = append(appItems, &mygo.MenuItem{Role: mygo.RoleQuit})
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Sonex", Submenu: appItems},
		{Label: "File", Submenu: []*mygo.MenuItem{
			{Label: "Open Audio…", Accelerator: "CmdOrCtrl+O", Click: func(*mygo.MenuItem, *mygo.Window) { a.pickAudioFile() }},
			{Label: "Open Folder…", Accelerator: "CmdOrCtrl+Shift+O", Click: func(*mygo.MenuItem, *mygo.Window) { a.pickAudioFolder() }},
			{Label: "Load Lyrics (.lrc)…", Accelerator: "CmdOrCtrl+Shift+L", Click: func(*mygo.MenuItem, *mygo.Window) { a.pickLyricsFile() }},
			{Label: "Load Cover Art…", Click: func(*mygo.MenuItem, *mygo.Window) { a.pickCoverFile() }},
			mygo.Separator(),
			{Label: "Play Built-in Demo", Click: func(*mygo.MenuItem, *mygo.Window) { a.selectDemo(true) }},
			{Label: "Capture System Audio", Click: func(*mygo.MenuItem, *mygo.Window) { a.selectCapture(true) }},
			{Label: "Capture Microphone", Click: func(*mygo.MenuItem, *mygo.Window) { a.selectCapture(false) }},
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
		{Label: "Playback", Submenu: []*mygo.MenuItem{
			{Label: "Play / Pause", Click: func(*mygo.MenuItem, *mygo.Window) { a.togglePlay() }},
			{Label: "Cycle Play Order", Accelerator: "S", Click: func(*mygo.MenuItem, *mygo.Window) { a.cyclePlayOrder() }},
			{Label: "Toggle Mute", Accelerator: "M", Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleMute() }},
		}},
		{Label: "View", Submenu: []*mygo.MenuItem{
			{Label: "Toggle Controls", Accelerator: "CmdOrCtrl+,", Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleDrawer(-1) }},
			{Label: "Music Playlist", Accelerator: "P", Click: func(*mygo.MenuItem, *mygo.Window) { a.togglePlaylist() }},
			{Label: "Optical Tuner", Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleDrawer(3) }},
			{Label: "Reset Camera", Accelerator: "R", Click: func(*mygo.MenuItem, *mygo.Window) { a.resetCamera() }},
			mygo.Separator(),
			{Label: "Toggle Lyrics", Accelerator: "L", Click: func(*mygo.MenuItem, *mygo.Window) { a.lyricsVisible.Set(!a.lyricsVisible.Peek()) }},
			{Label: "Toggle Focus Clock", Accelerator: "T", Click: func(*mygo.MenuItem, *mygo.Window) { a.showClock.Set(!a.showClock.Peek()) }},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
		}},
		{Role: mygo.RoleWindowMenu},
	}))
}

func (a *App) showAbout() {
	if runtime.GOOS == "darwin" {
		mygo.App.ShowAboutPanel(mygo.AboutPanelOptions{})
		return
	}
	version := mygo.App.Version()
	if version == "" {
		version = "Development"
	}
	a.jobs.Add(1)
	go func() {
		defer a.jobs.Done()
		result, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:        a.window,
			Type:          mygo.MessageInfo,
			Title:         "About Sonex",
			Message:       "Sonex · " + version,
			Detail:        "A native music player and real-time 3D audio visualizer.\nhttps://github.com/mengdu/sonex",
			Buttons:       []string{"Check for Updates…", "Close"},
			DefaultButton: 1,
			CancelButton:  1,
		})
		if err == nil && result.Button == 0 {
			updater.CheckForUpdates()
		}
	}()
}

func (a *App) aboutMenu(m *ui.Menu) {
	m.Item("About Sonex").OnClick(a.showAbout)
	m.Item("Check for Updates…").OnClick(updater.CheckForUpdates)
}

func (a *App) registerShortcuts() {
	ui.Shortcut(0, ui.KeySpace, a.togglePlay)
	ui.Shortcut(0, ui.KeyR, a.resetCamera)
	ui.Shortcut(0, ui.KeyBackslash, func() { a.toggleDrawer(3) })
	ui.Shortcut(0, ui.KeyTab, func() { a.toggleDrawer(-1) })
	ui.Shortcut(0, ui.KeyP, a.togglePlaylist)
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { a.toggleDrawer(-1) })
	ui.Shortcut(ui.Cmd, ui.KeyO, a.pickAudioFile)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyO, a.pickAudioFolder)
	ui.Shortcut(0, ui.KeyL, func() { a.lyricsVisible.Set(!a.lyricsVisible.Peek()) })
	ui.Shortcut(0, ui.KeyT, func() { a.showClock.Set(!a.showClock.Peek()) })
	ui.Shortcut(0, ui.KeyS, a.cyclePlayOrder)
	ui.Shortcut(0, ui.KeyM, a.toggleMute)
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.drawerOpen.Peek() {
			a.drawerOpen.Set(false)
		}
		if a.playlistOpen.Peek() {
			a.playlistOpen.Set(false)
		}
	})
}
