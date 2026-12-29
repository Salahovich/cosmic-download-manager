<img src="assets/icon.svg" width="64" height="64" alt="">

# Cosmic

A fast download manager for Windows, written in Go with [Wails](https://wails.io) and React.

**Status:** downloads direct `http` and `https` links, and videos from YouTube, X, Instagram, Facebook,
TikTok and many other sites. [docs/architecture.md](docs/architecture.md) explains how it works and what is missing.

![Cosmic with several downloads, one opened to show its connections](docs/cosmic.png)

Paste a link anywhere in the window, or press New download. Click a download to see what each
connection is doing: the coloured bar is the whole file, and each connection fills its own stretch.
The fastest connection is blue and the slowest is red.

![A playlist, with other options for one of its videos](docs/new-download.png)

![Statistics page with speed for each day](docs/statistics.png)

## Video sites

Paste a link to a video or a playlist, tick the videos you want, and choose a quality for all of them or
for each one. The first time, Cosmic asks to download
[yt-dlp](https://github.com/yt-dlp/yt-dlp), [Deno](https://deno.com) and [FFmpeg](https://ffmpeg.org), which
read the pages and join picture and sound. Videos that need an account work with your sign-in from
Firefox or a `cookies.txt` file, see Settings, Video sites. Videos protected with DRM never work.

## Develop

You need [Go](https://go.dev/dl/) 1.25 or later (it fetches 1.26 by itself), Node.js 24, and:

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
```

| Command | Does |
| --- | --- |
| `wails3 dev` | Runs the app and reloads on changes |
| `wails3 build` | Builds `bin/cosmic-download-manager.exe` |
| `npm run dev` in `frontend` | Runs only the interface, in a browser, with sample downloads |
| `go test ./internal/...` | Tests the engine |
| `npm test` in `frontend` | Tests the interface |
| `npm run site-icons` in `frontend` | Rebuilds the website icons after a change in `scripts/site-icons.mjs` |
| `npm run brand-glyphs` in `frontend` | Rebuilds the logos on file icons after a change in `src/fileTypes.ts` |

| Folder | Holds |
| --- | --- |
| `main.go` | Window and tray icon |
| `internal` | Download engine |
| `frontend/src` | Interface |
| `frontend/src/backend` | Connection to the engine, and the simulator |
| `docs` | Architecture and its diagrams |
| `build` | Icons, app details and build steps |

Glyphs on file icons come from [Lucide](https://lucide.dev). Website and program logos come from [Simple Icons](https://simpleicons.org) and
[SVG Logos](https://github.com/gilbarbara/logos) and are trademarks of their owners.
