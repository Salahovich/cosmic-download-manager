# Architecture of Cosmic

Status: built, for direct links, video sites and torrents. [Not done yet](#not-done-yet) lists what is missing.

| Read about | In |
| --- | --- |
| The states of a download, splitting, writing, limits, the security check | [engine.md](engine.md) |
| Video sites, torrents, archives and whole websites | [sources.md](sources.md) |
| The extension and the small window | [browser-extension.md](browser-extension.md) |
| How AI agents download files | [agents.md](agents.md) |
| The calls between the interface and the engine, long lists, motion | [interface.md](interface.md) |
| Tests, the installer and updates | [development.md](development.md) |

## What v1 does

Downloads files from `http` and `https` links, [videos from pages](sources.md#video-sites) such as YouTube, and [torrents](sources.md#torrents):
several files at once, several connections per file, pause and resume, a queue, a global speed limit
and one per download, a history, and statistics. An [extension](browser-extension.md) hands over downloads
from browsers, and [AI agents](agents.md) can ask for some. Everything survives a restart or a crash.

Not in v1: live streams, FTP and SFTP. [Later sources](#later-sources)
says where they fit. DRM-protected video is never supported.

"Fastest" means we use all the speed the line and the server allow. Several connections help when
the server limits each connection, or when the server is far away. When one connection already fills
the line, more connections win nothing, and the engine must notice that.

## Parts

### Engine

The engine knows nothing about Wails or the interface, so it can be tested alone and could later run
from a command line.

![Packages of the engine and what each one uses](diagrams/engine-parts.svg)

| Package | Job | Must not |
| --- | --- | --- |
| `main.go` | Opens the window and tray icon | Hold any download logic |
| `internal/app` | Wails service. Turns interface calls into engine calls and engine changes into events | Decide anything about downloads |
| `internal/engine` | Owns the list, the queue, the settings and the state of every download | Import Wails, or read from the network |
| `internal/fetch` | Asks servers, splits files, reads streams, runs connections, retries, limits speed | Know about the queue |
| `internal/video` | Turns a page into streams, picks a quality, joins picture and sound | Know about the queue |
| `internal/torrent` | Exchanges files with other people, keeps the pieces and the `.torrent` files | Know about the queue |
| `internal/grab` | Finds the files on the pages of a website | Know about the queue |
| `internal/assoc` | Offers Cosmic to Windows for magnet links and `.torrent` files | Know what a torrent is |
| `internal/tools` | Installs, updates and runs yt-dlp, Deno and FFmpeg | Know about videos |
| `internal/browser` | Connects browsers: passes on what the extension asks, writes its files, knows which browsers there are | Know about downloads |
| `internal/agent` | Speaks MCP with AI agents and passes on what they ask, adds Cosmic to their apps | Decide what an agent may do |
| `internal/door` | Brings questions of the programs that browsers and agents start to the running Cosmic | Know what they mean |
| `extension` | The extension itself, as files inside the program | Hold any download logic |
| `internal/secret` | Locks text with the key of the Windows user | |
| `internal/icons` | Gets the icons of websites and keeps them on disk | Ask anyone but the site itself |
| `internal/network` | Knows whether there is internet, and which proxy leads to it | Know about downloads |
| `internal/power` | Keeps the computer awake, sends it to sleep, shuts it down | Decide when |
| `internal/disk` | Creates, writes, checks and renames files, cleans file names | Know about HTTP |
| `internal/guard` | Checks a finished file for threats: antivirus, type and publisher | Ask anyone on the internet, or delete a file |
| `internal/store` | Reads and writes SQLite | Hold state of its own |
| `internal/lang` | Has the Arabic texts of the interface and the engine, and translates notifications and the tray menu | Translate what agents and the log read |
| `internal/model` | The shapes all of them share, with the JSON of `frontend/src/backend/types` | Do anything |

### Interface

Each folder of `frontend/src` may only use those above it, and `backend` and `lib` each other. A test checks
that, and that no file of the project is longer than 350 lines ([structure](../internal/structure)).

| Folder | Holds |
| --- | --- |
| `backend` | The contract with the engine (`types`), the connection to it, and a [simulator](../frontend/src/backend/simulator) for working on the interface in a browser |
| `lib` | Rules without a screen: formats, links, sites, lines of the list, waiting |
| `icons` | Icons of files, types and websites |
| `ui` | Parts that know nothing about downloads: dialog, menu, select, toast |
| `fields` | Fields that several forms share: quality, speed limit, calendar, files |
| `updates` | Newer versions of Cosmic |
| `add` | The form for new downloads, in the window and in the small window |
| `downloads` | The list, its toolbar, its motion and its dialogs |
| `stats`, `settings` | The two other pages |
| `small` | The window of one download from a browser or an AI agent |
| `app` | The main window, which puts all of it together |
| `styles` | The looks, one file for each part. Their order in `index.css` matters |

A component shows things, and a hook next to it holds how they behave. State that comes from the engine is never
changed here: the interface asks the engine, and gets the new state back.

## Storage

SQLite in the settings folder of the user, through `modernc.org/sqlite`, which needs no C compiler.
WAL mode, one writer.

![Tables downloads, parts, groups, hosts, settings, files and hours](diagrams/engine-tables.svg)

`files` and `hours` hold the statistics. They have no link to `downloads` on purpose, so removing a
download from the list does not change the past. `Clear statistics` empties both.

- `files` gets one row when a download finishes: largest, longest and fastest file, averages, types
  and websites come from here.
- `hours` has one row for each clock hour: bytes, seconds with at least one running download, and the
  highest total speed, measured over one second. Average speed is bytes divided by those seconds, so
  waiting and paused time does not make the internet look slow. A speed limit does lower the numbers.

One row an hour is under 9,000 rows a year, so nothing has to be thrown away or summed up.

Links can contain secret tokens. They are stored for resuming, but never written to logs. `access` has the
[cookies](browser-extension.md) of a download that came from a browser.

## Safety

- Only `http` and `https`. A redirect from `https` to `http` is refused.
- The server suggests the file name, so it is treated as hostile: no folders, no control characters,
  no names Windows reserves such as `CON`, no trailing dots, at most 200 characters.
- What yt-dlp and FFmpeg get from strangers stays harmless: a link comes after `--`, so it cannot be an
  option, their own settings files are ignored, and FFmpeg may only open the files it was given.
- Finished files get the Windows "from the internet" mark (`Zone.Identifier`), so SmartScreen and
  Office protect the person as they do with a browser.
- Every finished file is [checked](engine.md#security-check) by the antivirus, for its type and for its publisher, and Cosmic does not
  open one that is dangerous.
- Only the extension with the right id may start Cosmic from a browser, and Cosmic takes only web links from it.
- AI agents may only ask, unless the person lets them start downloads. They never open, change or delete a finished
  file, see [AI agents](agents.md).
- Certificates are always checked. There is no switch to turn that off.
- Nothing from the internet is ever shown in the app window.

## Later sources

FTP and SFTP can read from any offset. They fit below the splitting code, as another way to open a
range of a file.

## Not done yet

1. Benchmarks against aria2 and IDM, on a server with a limit per connection and on a far one. The
   goal is to be at least as fast as the best of them everywhere.
2. A certificate for the installer. Without one, Windows warns about it the first time.
3. A sign-in window for video sites, so that nobody needs Firefox or a `cookies.txt` file.
4. The browser extension in the stores of Chrome, Edge and Firefox.
