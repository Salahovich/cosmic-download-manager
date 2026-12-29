# Architecture of the download engine

Status: a plan. The interface exists and runs on a simulator
([simulator.ts](../frontend/src/backend/simulator.ts)). None of the Go packages below exist yet.

## What v1 does

Downloads files from `http` and `https` links: several files at once, several connections per file,
pause and resume, a queue, a global speed limit and one per download, a history, and statistics.
Everything survives a restart or a crash.

Not in v1: video sites, streams (HLS and DASH), torrents, FTP and SFTP, a browser extension.
[Later sources](#later-sources) says where they fit. DRM-protected video is never supported.

The interface already shows downloads from YouTube, X, Instagram and Facebook. A link to a page on
those sites is not a link to a file, so real downloads from them only work once the video sites step
is done. If they matter most, move that step forward in the [order of work](#order-of-work).

"Fastest" means we use all the speed the line and the server allow. Several connections help when
the server limits each connection, or when the server is far away. When one connection already fills
the line, more connections win nothing, and the engine must notice that.

## Parts

The engine knows nothing about Wails or the interface, so it can be tested alone and could later run
from a command line.

![Packages of the planned engine and what each one uses](diagrams/engine-parts.svg)

| Package | Job | Must not |
| --- | --- | --- |
| `main.go` | Opens the window and tray icon | Hold any download logic |
| `internal/app` | Wails service. Turns interface calls into engine calls and engine changes into events | Decide anything about downloads |
| `internal/engine` | Owns the list, the queue, the settings and the state of every download | Import Wails, or read from the network |
| `internal/fetch` | Asks servers, splits files, runs connections, retries, limits speed | Know about the queue |
| `internal/disk` | Creates, writes, checks and renames files, cleans file names | Know about HTTP |
| `internal/store` | Reads and writes SQLite | Hold state of its own |

## States

A download is always in one of five states. Only `engine` changes them. Finished is the end; the
other four can also be removed by the person.

![Queued, active, paused, failed and finished, and what moves a download between them](diagrams/engine-states.svg)

At start, every download that was active when the app closed becomes queued. The oldest queued
download starts whenever fewer than `simultaneous` are active.

## One download

![From the first request to the finished file, with and without ranges](diagrams/engine-download.svg)

**The first request is already the download.** The engine sends `GET` with `Range: bytes=0-`, not
`HEAD`, because many servers answer `HEAD` wrongly or not at all. The answer decides what happens:

| Answer | Meaning |
| --- | --- |
| `206` with `Content-Range` | The size is known and parts work. This connection goes on as part one |
| `200` | One stream. No parts, and pausing starts again from the beginning |
| `401`, `403` | The link needs a login or has expired |
| `404`, `410` | No file at this link |
| `429`, `503` | Too busy. Wait as long as `Retry-After` says, then use fewer connections |

When a link is only pasted and not yet downloaded, the engine reads the headers and closes the
connection.

**Each part gets its own TCP connection, with HTTP/1.1.** Go uses HTTP/2 when it can, and HTTP/2 puts
all requests to a server on one connection. Eight parts would then share the speed of one. The
transport for parts therefore allows HTTP/1.1 only (`http.Transport.Protocols`).

**No compression.** Go asks for gzip by itself, and then sizes and offsets no longer match. Every
request sends `Accept-Encoding: identity`.

**The file must stay the same.** Every later request sends `If-Range` with the strong `ETag`, or with
`Last-Modified` when there is none. If the server answers `200`, the file has changed: parts from two
versions must never be mixed, so the download starts again. Without either header, the engine compares
the size only.

### Splitting

This is the part that decides how fast Cosmic is.

1. Start with 4 connections, or fewer when a part would be smaller than 4 MB.
2. When a connection finishes its part, it takes over the second half of the part that **would finish
   last**, judged by bytes left and current speed. No connection stands idle, and the end does not
   wait for the slowest one.
3. With automatic connections, add 2 every 2 seconds while the total speed grows by at least 10 %.
   Stop at 16, or at the first sign that the server refuses. The number that worked is kept per
   server in `hosts` and used next time.
4. A connection slower than a fifth of the average for 10 seconds is closed and opened again.

A split moves the end of a part while its connection is still running. Each part has a lock. A
connection claims the next bytes under that lock before it writes them, and a split under the same
lock can only take bytes that nobody has claimed. When the connection reaches the new end, it stops.

The numbers 4, 16, 10 % and 2 seconds are first guesses. The [benchmarks](#tests) decide.

### Writing to disk

- **One file, written in place.** Parts are written straight to their offset with `WriteAt`, so there
  is nothing to join at the end. Until it is complete, the file is called `name.ext.cosmic`.
- **The file must be sparse on Windows.** Otherwise NTFS fills everything before the first far write
  with zeros. Measured on the development computer, the first write at the end of a 4 GB file took
  2.18 seconds normally and 0.5 milliseconds in a sparse file (`FSCTL_SET_SPARSE`).
- **Buffers are reused**, 256 KB per connection, so memory stays the same for a file of any size.
- **Free space is checked** before the start. A full disk pauses the download and says so.
- **At the end:** check that the parts cover the whole size, flush, then rename without replacing.
  If the name is taken, the file becomes `name (1).ext`.

### Crashes and lost power

Every 5 seconds the engine notes how far each part is, flushes the file, and only then saves those
numbers. The saved progress can be behind the disk, but never ahead of it. At worst, 5 seconds are
downloaded again.

### Errors

A dropped connection affects one part. That part waits 1, 2, 4, 8, then 16 seconds, with some
randomness, and continues where it stopped. The count returns to zero as soon as bytes arrive. After
`tries` attempts without a single byte (5 unless changed in the settings), the download fails, and
everything received is kept.

A connection that sends nothing for 30 seconds counts as dropped. If the computer has no network at
all, downloads wait and do not fail.

Every failure has a sentence saying what happened and one saying what to do, as `Failure` in
[types.ts](../frontend/src/backend/types.ts) asks.

### Speed limits

There is one global limit, and each download can have its own, which replaces the global one.

| `speedLimit` of the download | Meaning |
| --- | --- |
| `null` | Shares the global limit with all other downloads like it |
| a number | Has exactly this limit, even when it is higher than the global one |
| `0` | Has no limit at all |

Each limit is a token bucket (`golang.org/x/time/rate`). A connection asks one bucket before reading:
the one of its download if there is one, otherwise the global one. Never both. Downloads with their
own limit therefore do not use up the global limit, and the total can be higher than the global
number. Reading slower makes the server send slower, so nothing piles up in memory. A change applies
at once, without a new connection.

### Changing a download

`Edit` changes one or several downloads, in any state:

- **Name and folder.** While a download is running, only the final name and place change, and the
  `.cosmic` file moves at the end. When it is finished, the file on disk is renamed or moved. Moving
  to another drive is a copy followed by a delete, and the delete waits until the copy is complete.
- **Link.** For links that have expired. The engine asks the new link first. It keeps the received
  parts only when the size and the strong `ETag` are the same. Otherwise it says that this is a
  different file and starts again.
- **Connections.** Fewer: connections stop when they reach the end of their part. More: running parts
  are split.
- **Speed limit.** The connections of the download move to the other bucket.

With `sortByKind`, `Add` puts a file in a folder for its type, such as `Downloads/Video`. Files that
are already in the list stay where they are.

## Storage

SQLite in the settings folder of the user, through `modernc.org/sqlite`, which needs no C compiler.
WAL mode, one writer.

![Tables downloads, parts, hosts, settings, files and hours](diagrams/engine-tables.svg)

`files` and `hours` hold the statistics. They have no link to `downloads` on purpose, so removing a
download from the list does not change the past. `Clear statistics` empties both.

- `files` gets one row when a download finishes: largest, longest and fastest file, averages, types
  and websites come from here.
- `hours` has one row for each clock hour: bytes, seconds with at least one running download, and the
  highest total speed, measured over one second. Average speed is bytes divided by those seconds, so
  waiting and paused time does not make the internet look slow. A speed limit does lower the numbers.

One row an hour is under 9,000 rows a year, so nothing has to be thrown away or summed up.

Links can contain secret tokens. They are stored for resuming, but never written to logs.

## Between the interface and the engine

[types.ts](../frontend/src/backend/types.ts) is the contract. The Go service offers the same calls,
and Wails generates the TypeScript for them.

| Interface | Go service | Note |
| --- | --- | --- |
| `getState` | `State() AppState` | Once, when the window opens |
| `onState` | event `changes` | See below |
| `inspect` | `Inspect(ctx, url) (LinkInfo, error)` | Stops after 15 seconds |
| `add` | `Add([]NewDownload) error` | |
| `pause`, `resume` | `Pause(ids)`, `Resume(ids)` | Resume also retries failed ones |
| `edit` | `Edit(ids, changes) error` | See [Changing a download](#changing-a-download) |
| `remove` | `Remove(ids, deleteFiles)` | Waits until the file is closed |
| `open`, `showInFolder` | `Open(id)`, `ShowInFolder(id)` | Take an id, never a path |
| `updateSettings` | `UpdateSettings(changes)` | Applies to running downloads |
| `getStats` | `Stats(days) Stats` | Summed up in SQL when the page asks |
| `clearStats` | `ClearStats() error` | |

The engine reports changes as they happen. `app` collects them and sends at most 4 events a second,
each with only the downloads that changed and a running number. A small adapter in the interface
merges them into the state it already has. If a number is missing, it asks for the whole state. While
the window is hidden, nothing is sent.

Selecting, sorting and filtering happen in the interface alone. The engine only gets the ids.

**Website icons** also stay in the interface. The logos of 87 well-known sites are built into the app
([sites.ts](../frontend/src/sites.ts)), so showing a list never asks the internet for anything. Other
sites get a tile with their first letter.

To switch over, `frontend/src/backend/index.ts` exports the adapter instead of the simulator. No
component changes.

## Safety

- Only `http` and `https`. A redirect from `https` to `http` is refused.
- The server suggests the file name, so it is treated as hostile: no folders, no control characters,
  no names Windows reserves such as `CON`, no trailing dots, at most 200 characters.
- Finished files get the Windows "from the internet" mark (`Zone.Identifier`), so SmartScreen and
  Office protect the person as they do with a browser.
- Certificates are always checked. There is no switch to turn that off.
- Nothing from the internet is ever shown in the app window.

## Tests

- **A bad server on purpose.** A local test server that ignores ranges, reports a wrong size, drops
  connections, stalls, changes the file halfway, or answers `429`. Every download must end with the
  right SHA-256, or with a clear failure.
- **Kill test.** Start a download in a separate process, kill it at a random moment, start again,
  compare the hash. Many rounds.
- **Race detector** on all engine tests, because splitting is where the risk is.
- **Benchmarks** against aria2 and IDM with the same files, from a server with a limit per
  connection, a far server, and a fast local one.

Goals, not results: on every benchmark at least as fast as the best of the others; a full 1 Gbit/s
line with less than one processor core; engine memory below 100 MB with 5 downloads of 16 connections.

## Later sources

FTP and SFTP can read from any offset. They fit below the splitting code, as another way to open a
range of a file. Video sites and torrents do not work that way: yt-dlp and a torrent library manage
their own pieces. They plug in one level higher, beside `fetch`, and report the same progress to
`engine`. The interface for that is written when the second kind of source arrives, not before.

## Order of work

1. `disk`, `store`, and `fetch` with one connection. Kill test passes.
2. Parts and splitting. Bad server tests and first benchmarks.
3. Queue, retries, both kinds of speed limit, failures, editing, statistics.
4. `app` and the adapter. The simulator stays for interface work.
5. Windows: notifications, start with Windows, "from the internet" mark, installer.
6. After v1: browser extension, then video sites, then torrents.
