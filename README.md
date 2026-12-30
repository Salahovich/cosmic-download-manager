<img src="assets/icon.svg" width="64" height="64" alt="">

# Cosmic

A fast download manager for Windows, written in Go with [Wails](https://wails.io) and React.

**[Website, with a demo that runs in your browser](https://salahovich.github.io/cosmic-download-manager/)** ·
**[Download](https://github.com/Salahovich/cosmic-download-manager/releases/latest)** ·
[What is new](CHANGELOG.md)

**Status:** downloads direct `http` and `https` links, videos from YouTube, X, Instagram, Facebook,
TikTok and many other sites, and torrents. [docs/architecture.md](docs/architecture.md) explains how it works and what is missing.

![Cosmic with several downloads, one opened to show its connections](docs/cosmic.png)

Paste a link anywhere in the window, or press New download. Click a download to see what each connection is
doing: the blocks are the whole file, and each connection fills its own stretch. Blue ones are the
fastest, red ones the slowest. Point at a stretch to see its speed, or switch to one line with a list of all
connections. For a torrent, the blocks show which pieces are there and whether anybody has the rest.

Several links at once become a group that opens and closes with a click. Unfinished downloads can also be
selected and grouped later. Websites show their own icon. The headings of the list close with a click too, and `Ctrl` `B` shrinks the
sidebar to its icons.

Downloads can also wait. The clock in the new download window, or Snooze in the menu of a download, starts it at a
time you choose, such as at night. The list icon next to the clock queues several downloads, so that they run one
after another when nothing else does. Cosmic has to be running then, in the tray is enough.

A ZIP, 7z, RAR or ISO file does not have to come as a whole. **Choose files inside** shows what is in it before the download,
and only the files you tick are fetched and unpacked. Some 7z and RAR files pack many files together. Then the window says how
much has to come for your choice.

The computer stays awake while something is downloading. When the internet is gone, downloads wait and go on by
themselves. The power icon at the top puts the computer to sleep or shuts it down when everything is done. Paste
the checksum of a file in the new download window, or later under Checksum in its menu, and Cosmic compares it.
Settings, Network has the proxy.

Every complete file goes through a security check on your computer: your antivirus looks at it, and Cosmic compares it with
its name and looks who made a program. The list then says whether it is good, unsure or bad, and a click on that says why. Cosmic does not open a
bad file. Settings, Downloads turns the check off.

![The same downloads as icons, with their progress around them](docs/icons.png)

![A playlist, with other options for one of its videos](docs/new-download.png)

![Statistics page with speed for each day](docs/statistics.png)

Settings, Appearance has six themes, each for light and dark.

![The six themes, with Nebula chosen](docs/themes.png)

Cosmic speaks English and Arabic. It starts in the language of Windows, and Settings, Appearance has the other one.

![Cosmic in Arabic, from right to left](docs/arabic.png)

## Files on a website

Paste a link to a page and press "Find files on this page". Cosmic lists its pictures, videos, sounds and other files, and
on request also those of the pages it links to, or of the whole website. Leave out the kinds you do not want, then tick the
files. Cosmic stays on that website, and does not read pages that the website keeps from programs. Download only what you
are allowed to.

## Browsers

![The settings page that connects browsers](docs/browsers.png)

Settings, Browsers connects Chrome, Edge, Firefox, Opera, Opera GX, Brave, Vivaldi, Chromium, LibreWolf,
Waterfox, Zen and Floorp with a small extension. From then on, Cosmic takes over what the browser is about to download,
also files behind a sign-in. A right click on a link, a selection or a page with a video sends it to Cosmic, and the
button in the toolbar lists all files on a page. If Cosmic cannot get a file, the browser downloads it as always.

A video that is playing gets a button, Download video, on almost any website. Live streams and protected videos (DRM)
have none.

![The small window: a new download, its progress, and the finished file](docs/small-window.png)

Such a download gets a small window of its own, so Cosmic itself stays in the tray. Close it and it comes back when the
file is there. Both that and the question before each download can be turned off.

The extension is not in the stores yet, so you load it from a folder that Cosmic shows you. Firefox forgets such an
extension when it closes. The extension needs Firefox 140 or later.

## AI agents

![An AI agent asks for a download, in the small window](docs/agent.png)

Settings, AI agents connects Claude Code, Claude Desktop, Codex, Cursor, VS Code with Copilot and Gemini CLI with one click, and
any other app that can use MCP servers. Then tell the agent what you need, such as "download the latest Blender and unpack it".

Cosmic shows you each request before it starts, and you can change it or say no. You can also let agents start downloads
themselves, or turn them off. Each of their downloads has the name of the agent in the list, and the settings page
shows what agents did. They cannot open or delete your files. [How it works](docs/agents.md)

## Video sites

Paste a link to a video or a playlist, tick the videos you want, and choose a quality for all of them or
for each one. The first time, Cosmic asks to download
[yt-dlp](https://github.com/yt-dlp/yt-dlp), [Deno](https://deno.com) and [FFmpeg](https://ffmpeg.org), which
read the pages and join picture and sound. Videos that need an account work with your sign-in from
Firefox or a `cookies.txt` file, see Settings, Video sites. Videos protected with DRM never work.

## Torrents

Paste a magnet link, or drop a `.torrent` file on the window. Tick the files you want, now or later in the details of the
download, which also show who you exchange it with. Torrents come from other people: they can see your internet address,
and Cosmic gives them parts of the files too. Settings, Torrents says how long and how fast, and lets Windows open magnet
links and `.torrent` files with Cosmic. When a link leads to a `.torrent` file, "Only the .torrent file" saves that file
itself. Download and share only what you are allowed to.

## Develop

You need [Go](https://go.dev/dl/) 1.25 or later (it fetches 1.26 by itself), Node.js 24, and:

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
```

| Command | Does |
| --- | --- |
| `wails3 dev` | Runs the app and reloads on changes |
| `wails3 build` | Builds `bin/cosmic-download-manager.exe` |
| `wails3 package` | Also makes the installer, `bin/Cosmic-<version>-setup.exe`. It needs [NSIS](https://nsis.sourceforge.io) 3: put `makensis` in the PATH, or add `MAKENSIS=<its path>` |
| `go run ./cmd/licenses` | Writes the licences that **Settings › About** shows, after a change of dependencies |
| `npm run dev` in `frontend` | Runs only the interface, in a browser, with sample downloads |
| `go run ./cmd/testfiles` | Serves files from this computer to try Cosmic with, see below |
| `go test ./internal/...` | Tests the engine |
| `npm test` in `frontend` | Tests the interface |
| `node --test "extension/*.test.js"` | Tests the rules of the browser extension |
| `npm run site-icons` in `frontend` | Rebuilds the website icons after a change in `scripts/site-icons.mjs` |
| `npm run brand-glyphs` in `frontend` | Rebuilds the logos on file icons after a change in `src/icons/fileTypes.ts` |

| Folder | Holds |
| --- | --- |
| `main.go` | Window and tray icon |
| `internal` | Download engine |
| `extension` | Browser extension. `go run ./cmd/extension` packs it for the stores |
| `store` | Texts, pictures and privacy policy for the extension stores |
| `cmd` | Small programs for the work on Cosmic: test files, licences, versions, the extension |
| `frontend/src` | Interface, with a folder for each part |
| `site` | The website. `node site/build.mjs` puts it together in `site/dist` |
| `.github` | Checks for every pull request, the release and the website |
| `docs` | How it works. Begin with [architecture.md](docs/architecture.md), which also lists all packages and folders |
| `build` | Icons, app details and the installer |

### A new version

1. `go run ./cmd/release version 0.2.0` writes the version everywhere, and makes room for it in [CHANGELOG.md](CHANGELOG.md).
2. Say there what is new, and merge both into `master`.

GitHub does the rest: it tests everything, publishes the installer with the lines of the changelog, signs the update, and
puts the new version on the website. Every installed Cosmic finds it within half a day.
[docs/development.md](docs/development.md#releases) explains the steps and the key.

### Test files

`go run ./cmd/testfiles` opens a page with twelve files. They are made on this computer and never use the
internet, but they behave like real downloads: their speed goes up and down, one is 1 GB, one does not tell
its size, one loses its connection again and again, one needs a cookie, and one is refused. Download tries the
browser extension and the small window. Copy all links is for pasting them in Cosmic. `-speed 50` makes them faster.

For a very long list, open the interface in a browser with `?downloads=5000` at the end of the address, and for
torrents with `?torrents`.

Torrents use [anacrolix/torrent](https://github.com/anacrolix/torrent), under the Mozilla Public License 2.0.
Glyphs on file icons come from [Lucide](https://lucide.dev). Website and program logos come from [Simple Icons](https://simpleicons.org) and
[SVG Logos](https://github.com/gilbarbara/logos) and are trademarks of their owners.
