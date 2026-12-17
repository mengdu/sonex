<p align="center">
  <img src="resources/icon.png" width="128" height="128" alt="Sonex icon">
</p>
<h2 align="center">Sonex</h2>
<p align="center">A native music player that turns sound into a living 3D landscape.</p>

<p align="center">
Sonex is a native Go recreation of <a href="https://github.com/yin-yizhen/sonic-topography">sonic-topography</a>, built with <a href="https://github.com/egoist/mygo">MyGo</a>. It combines local music playback, live audio capture, and a GPU-rendered audio visualizer across macOS, Windows, and Linux.
</p>

<p align="center">
  <img src="./preview.png" width="100%" alt="Sonex music player and 3D audio visualizer">
</p>

## Features

- **Native Desktop UI**: GPU-rendered interface for macOS, Windows, and Linux, built entirely in Go.
- **Music Playback**: Open audio files or folders, manage a playlist, and switch between sequential, repeat-one, and shuffle playback.
- **Audio Formats**: Play WAV, AIFF, MP3, FLAC, Ogg Vorbis, MP4/ALAC, and AAC with built-in Go codecs.
- **Live Audio Visualization**: Visualize system audio or microphone input, or explore the built-in electronic demo.
- **3D Audio Landscape**: Sound-reactive terrain, floating crystals, meteors, and ripples with adjustable EQ, motion, and camera controls.
- **Synchronized Lyrics**: Load sidecar `.lrc` files and display karaoke lyrics alongside playback.
- **Album Artwork**: Load cover art and use its colors to create adaptive day and night palettes.
- **Focus Tools**: Show a focus clock and Pomodoro timer over the landscape.
- **Customizable Appearance**: Choose from 13 built-in themes and adjust blur, dispersion, vignette, and film grain.
- **Auto-Updates**: Check for new releases from the application menu and install signed updates.

## Download

Installers and archives are published on [GitHub Releases](https://github.com/mengdu/sonex/releases).

| Platform | Architectures | Downloads |
| --- | --- | --- |
| macOS | Apple silicon (`arm64`), Intel (`amd64`) | `.dmg` |
| Windows | `amd64`, `arm64` | `.exe` installer |
| Linux | `amd64`, `arm64` | `.deb`, `.rpm`, `.tar.gz` |

Each release includes `SHA256SUMS`, installation scripts, and signed update archives and manifests. On Linux, use `install.sh` for a per-user installation that supports in-app updates.

### macOS Installation

Requires macOS 13 Ventura or later on Intel or Apple silicon.

Sonex is currently not signed with an Apple Developer ID or notarized by Apple, so macOS may block it on first launch.

1. Download the `.dmg` for your Mac: `arm64` for Apple silicon or `amd64` for Intel.
2. Open the `.dmg` and drag **Sonex.app** into **Applications**.
3. Open Sonex from **Applications**. If macOS blocks it, dismiss the warning.
4. Open **System Settings → Privacy & Security**, scroll to **Security**, and click **Open Anyway** for Sonex.
5. Authenticate if prompted, then click **Open** to confirm.

Only grant this exception to a copy downloaded from this project's [GitHub Releases](https://github.com/mengdu/sonex/releases). See [Apple's instructions for opening blocked apps](https://support.apple.com/en-us/102445).

## Development

Requires Go 1.27.3 or later. No Node.js frontend or C compiler is needed.

```sh
./dev.sh    # Run in development mode
./build.sh  # Build for the current platform into dist/

CGO_ENABLED=0 go test ./...
```

The equivalent commands, also usable from Windows, are:

```sh
go tool mygo dev
go tool mygo build
```

Build specific targets with MyGo:

```sh
go tool mygo build -platform darwin/arm64,darwin/amd64
go tool mygo build -platform windows/amd64,windows/arm64
go tool mygo build -platform linux/amd64,linux/arm64
```

Creating macOS disk images requires macOS. Windows installers require NSIS; MyGo downloads it automatically on Windows. Local builds without the update signing private key omit signed update files.
