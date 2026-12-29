<img src="assets/icon.svg" width="64" height="64" alt="">

# Cosmic

A fast download manager for Windows, written in Go with [Wails](https://wails.io) and React.

**Status:** downloads direct `http` and `https` links. Videos from pages such as YouTube do not work
yet. [docs/architecture.md](docs/architecture.md) explains how it works and what is missing.

![Cosmic with several downloads, one opened to show its connections](docs/cosmic.png)

Each bar is the whole file, and each connection fills its own stretch. The fastest connection is
blue and the slowest is red.

![Statistics page with speed for each day](docs/statistics.png)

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

| Folder | Holds |
| --- | --- |
| `main.go` | Window and tray icon |
| `internal` | Download engine |
| `frontend/src` | Interface |
| `frontend/src/backend` | Connection to the engine, and the simulator |
| `docs` | Architecture and its diagrams |
| `build` | Icons, app details and build steps |

Website logos come from [Simple Icons](https://simpleicons.org) and
[SVG Logos](https://github.com/gilbarbara/logos) and are trademarks of their owners.
