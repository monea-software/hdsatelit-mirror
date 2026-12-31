# HD Satelit Mirror, for Windows, Linux and Mac

**Version 0.8.3 alpha**, for testers

A small program for computers. Opened, it shows the screen of the HD Satelit receiver in your home, with its menus, its picture and its sound;
the keyboard and the mouse do what its remote control does. The receiver is found by itself, once. No lists, no tuner, no settings.

**On the receiver:** HD Satelit 0.8.2 with its latest update (menu, Software update), or a newer version. The program does not work with other images.

**On the computer:** Windows 10 or 11 (x64); a Linux from 2022 or newer (x86-64), for example Ubuntu 22.04 or Debian 12; macOS 13 or newer, Apple or Intel.

The page of the program, with the ready-made downloads: https://stb.hdsatelit.com/mirror/
Questions and problems: https://stb.hdsatelit.com/forum/

## The keys

| Key | What it does |
|---|---|
| arrows, Enter, Esc | the arrows, OK and EXIT of the remote control |
| M, E, I, T, L | menu, guide, info, teletext, list of channels; with a text field open on the receiver, letters are written there |
| digits, Space, Backspace | digits, pause, back |
| PageUp, PageDown | channel up and down |
| F1, F2, F3, F4 | red, green, yellow, blue |
| + and - | the sound of this program (the receiver keeps its own) |
| F11 | full screen |
| F10, or the mouse at the bottom edge | a row of buttons |
| mouse | click on a row = OK, right button = back, wheel = up and down, wheel button = menu |

## Build it yourself

The program is written in Go and needs no C compiler; [go.mod](go.mod) says which Go. From any system, for any of them:

```
bash packaging/program.sh out "windows/amd64 linux/amd64 darwin/arm64 darwin/amd64"
```

It loads three libraries, which lie beside it: SDL 3, SDL_ttf 3 and libmpv. For Windows and Mac, SDL and SDL_ttf are the ones their authors publish;
the others are built from the sources of their authors with [packaging/libraries/build.sh](packaging/libraries/build.sh), which also says how to run
it. The exact sources and their sums are in [packaging/libraries/versions.txt](packaging/libraries/versions.txt).

| Package | How |
|---|---|
| Windows, installer | `python packaging/windows/build.py PROGRAM.exe LIBRARIES OUTPUT` (Inno Setup 6.3 or newer) |
| Linux, .deb and AppImage | `bash packaging/linux/build.sh PROGRAM LIBRARIES FALLBACK OUTPUT` |
| Mac, .dmg | [.github/workflows/mac.yml](.github/workflows/mac.yml), or `packaging/mac/build.sh` on a Mac |

## Try it

`go test .` tries the parts that need no window. `tools/try_program.py` starts the program and uses it, with keys and mouse, against receivers that
are not real, on addresses of the computer itself; `tools/make_channel.sh` makes the channel they send. On Windows nothing is seen: the program runs
on a desktop of its own. On Linux: `tools/try_linux.sh`, in clean systems. `tools/try_installer.py` tries the
installer for Windows.

## What is where

| File | What |
|---|---|
| `main.go`, `app.go` | the window and what it shows: which receiver, its screen, what is said when it does not answer |
| `input.go`, `keys.go` | the keyboard and the mouse, and how they reach the receiver |
| `receiver.go`, `search.go`, `net.go` | what the receiver is and what it is doing, through its web interface; the search in the house |
| `link.go`, `layer.go` | the menus of the receiver, as it sends them |
| `player.go`, `video.go`, `mpv.go` | the picture and the sound of the channel |
| `sheet.go`, `text.go`, `texts/`, `fonts/` | the windows of the program itself, its texts in 36 languages and the letters for them |
| `news.go` | says when there is a newer version; it installs nothing |
| `probe.go` | the orders the tests give (`--probe`) |

The program opens no port and waits for nobody: it only asks the receiver, and once at the start our site whether there is a newer version.

## License

GNU GPL, version 2 only, like the rest of HD Satelit, with an exception for the libraries below. The text is in [LICENSE](LICENSE).
Copyright (C) 2026 Monea Software.

| Library | License |
|---|---|
| [mpv](https://github.com/mpv-player/mpv) (libmpv), with [FFmpeg](https://ffmpeg.org), [libplacebo](https://code.videolan.org/videolan/libplacebo) | LGPL 2.1 or later |
| inside libmpv: [libass](https://github.com/libass/libass) ISC, [dav1d](https://code.videolan.org/videolan/dav1d) BSD, [FreeType](https://freetype.org) FTL, [HarfBuzz](https://github.com/harfbuzz/harfbuzz) MIT, [FriBidi](https://github.com/fribidi/fribidi) LGPL 2.1, [zlib](https://zlib.net) zlib; on Windows also [shaderc](https://github.com/google/shaderc) and [SPIRV-Cross](https://github.com/KhronosGroup/SPIRV-Cross) Apache 2.0 | as said |
| [SDL](https://github.com/libsdl-org/SDL) 3, [SDL_ttf](https://github.com/libsdl-org/SDL_ttf) 3 | zlib |
| [purego](https://github.com/ebitengine/purego) | Apache 2.0 |
| [Go](https://go.dev), golang.org/x/sys, golang.org/x/text | BSD |
| [Noto](https://github.com/notofonts) fonts (parts of them) | SIL OFL 1.1 |

"Windows" is a trademark of Microsoft, "Linux" of Linus Torvalds, "Mac" and "macOS" of Apple. HD Satelit is an independent project.
