# Architecture of the download engine

Status: built, for direct links, video sites and torrents. [Not done yet](#not-done-yet) lists what is missing. In a browser the
interface still runs on a simulator ([simulator.ts](../frontend/src/backend/simulator.ts)), so it can
be worked on without the engine.

## What v1 does

Downloads files from `http` and `https` links, [videos from pages](#video-sites) such as YouTube, and [torrents](#torrents):
several files at once, several connections per file, pause and resume, a queue, a global speed limit
and one per download, a history, and statistics. An [extension](#browser-extension) hands over downloads
from browsers. Everything survives a restart or a crash.

Not in v1: live streams, FTP and SFTP. [Later sources](#later-sources)
says where they fit. DRM-protected video is never supported.

"Fastest" means we use all the speed the line and the server allow. Several connections help when
the server limits each connection, or when the server is far away. When one connection already fills
the line, more connections win nothing, and the engine must notice that.

## Parts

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
| `extension` | The extension itself, as files inside the program | Hold any download logic |
| `internal/secret` | Locks text with the key of the Windows user | |
| `internal/icons` | Gets the icons of websites and keeps them on disk | Ask anyone but the site itself |
| `internal/network` | Knows whether there is internet, and which proxy leads to it | Know about downloads |
| `internal/power` | Keeps the computer awake, sends it to sleep, shuts it down | Decide when |
| `internal/disk` | Creates, writes, checks and renames files, cleans file names | Know about HTTP |
| `internal/guard` | Checks a finished file for threats: antivirus, type and publisher | Ask anyone on the internet, or delete a file |
| `internal/store` | Reads and writes SQLite | Hold state of its own |
| `internal/model` | The shapes all of them share, with the JSON of `types.ts` | Do anything |

## States

A download is always in one of five states. Only `engine` changes them. Finished is the end; the
other four can also be removed by the person.

![Queued, active, paused, failed and finished, and what moves a download between them](diagrams/engine-states.svg)

At start, every download that was active when the app closed becomes queued. The oldest queued
download starts whenever fewer than `simultaneous` are active.

### Snooze and queue

Both are ways to wait as `queued`, and the rules are in [waiting.go](../internal/engine/waiting.go).

- **Snoozed** (`startAt`): the queue passes over it until its time. Then it is the next one, but it still waits
  for a free place. An active, paused or failed download can be snoozed too and goes on where it stopped. Pausing
  forgets the time.
- **One after another** (`oneByOne`): it starts only while nothing else is active, after everything else that waits.
- **Start now** ends both. Several at once still go one after another if they did before.

While something is snoozed, the engine looks at the clock at least every 20 seconds, because one long timer would
be late after the computer slept. Cosmic does not wake the computer. A time that passed while Cosmic was closed or
the computer slept counts as soon as they are back.

### Without the internet

When a connection breaks, the engine asks Windows whether there is internet at all
([internet.go](../internal/engine/internet.go)). If not, the download goes back to `queued` with the step
`offline`, instead of using up its tries and failing. Every 2 seconds the engine looks whether the internet is
back. Windows can be wrong about it, so the downloads get one more try every 30 seconds anyway. Computers in the
same building do not need the internet, so they never wait for it.

### Awake, and what comes after

The computer does not go to sleep while a download runs, and for up to 30 minutes while downloads wait for the
internet. A setting turns that off.

The person can also choose what happens once, when nothing is left to download: sleep, shut down, or close
Cosmic ([done.go](../internal/engine/done.go)). Paused and failed downloads do not hold it up, snoozed ones do. The
last minute shows a countdown, and anything new to download takes it back.

### Checksum

A checksum of the person is compared when the file is complete. The file stays even when they differ, because
the checksum can be the wrong one too, but the list, the notification and the dialog say so.

### Security check

A complete file is checked before anybody hears that it is finished
([guard](../internal/guard), [security.go](../internal/engine/security.go)). Everything happens on this computer:

| Check | How | When it finds something |
| --- | --- | --- |
| Antivirus | Windows hands the file to the antivirus of the person, as it does for browsers | Bad |
| Type | The first bytes are compared with the name: a program that calls itself a document, or `invoice.pdf.exe` | Bad. A web page instead of the file is only unsure |
| Publisher | Windows checks the signature of a program | Changed or withdrawn is bad, none is unsure |

The worst finding becomes the result, which is good, unsure or bad, with a title, and a sentence that a click on it shows. A
folder is checked file by file. Without an antivirus that is on and up to date, the result is unsure and never good.

For the engine the file is finished, with the step `scanning`. For the person it stays in progress until the result is
there: the row says that the download is complete, and a spinner stands where the result will be. The notification, the
group, and what comes when everything is done wait for it too. The queue does not: the next
download starts at once. Three files are checked at the same time at most. The engine saves that a check is due before
it starts, so one that was interrupted begins again at the next start.

**Cosmic does not open a bad file,** but it never deletes one. That is up to the antivirus and the person. Security
check in the settings turns all of it off. Then the antivirus still watches the disk, as always, only Cosmic says nothing
about it. Downloads from before the check, or while it was off, have no result.

The check calls parts of Windows that insist on a thread of their own kind. Notifications can leave a thread in the
wrong one, so `withCOM` looks for another. Windows also unloads those parts while its own threads still run in them,
which would end Cosmic, so `stay` keeps them loaded.

### Proxy

All of Cosmic goes through the same proxy: files, icons, the video tools and yt-dlp. By default it is the one of
Windows, with its exceptions and its script if there is one. Cosmic never searches the network for a script, as
Windows can, because that is slow and anyone in the network could answer. The password is locked with the key of
the Windows user, and other programs get it in their environment, where nobody else can see it.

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
`Last-Modified` when there is none. If the server answers `200` three times, the file has changed:
parts from two versions must never be mixed, so the download starts again. Without either header, the
engine compares the size only.

Some addresses lead to several servers that disagree about the `ETag`. After two new starts, the
engine uses one connection from beginning to end, which always fits together.

### Splitting

This is the part that decides how fast Cosmic is.

1. Start with 4 connections, or fewer when a part would be smaller than 4 MB.
2. When a connection finishes its part, it takes over the second half of the part that **would finish
   last**, judged by bytes left and current speed. No connection stands idle, and the end does not
   wait for the slowest one.
3. The other connections start only after the server has accepted the first one.
4. With automatic connections, add 2 every 2 seconds while the total speed grows by at least 10 %.
   Stop at 16, or at the first sign that the server refuses. The number that worked is kept per
   server in `hosts` and used next time.
5. When a server refuses a connection while others are running, that connection ends and the others
   take over its part. Servers refuse in many ways: `429`, `403`, a dropped connection, or a page
   instead of the file. The last connection never gives up its place, it waits and tries again.
6. A connection slower than a fifth of the average for 10 seconds is closed and opened again.

A split moves the end of a part while its connection is still running. Each part has a lock. A
connection claims the next bytes under that lock before it writes them, and a split under the same
lock can only take bytes that nobody has claimed. When the connection reaches the new end, it stops.

The numbers 4, 16, 10 % and 2 seconds are first guesses. Benchmarks against other download managers
have to decide.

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

A connection that sends nothing for 30 seconds counts as dropped.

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
- **Link.** For links that have expired. The download continues at once, and `If-Range` proves that
  it is the same file. If it is another file, or the server cannot prove it, it starts again.
- **Connections.** Fewer: connections stop when they reach the end of their part. More: running parts
  are split.
- **Speed limit.** The connections of the download move to the other bucket.
- **Quality**, for videos. It is another file, so the download starts again.

With `sortByKind`, `Add` puts a file in a folder for its type, such as `Downloads/Video`. Files that
are already in the list stay where they are.

### Groups

A group is a name, and whether it is open in the list. Each download belongs to one at most (`group_id`).
Several links that are added together become one group. Only unfinished downloads can be put in a group
later, but a download that finishes stays in its group. When everything in a group
is finished, the group ends and its files join the other finished ones.

## Video sites

![From a link to one file: reading the page, downloading, joining](diagrams/engine-video.svg)

**yt-dlp reads the page, Cosmic downloads.** Sites change all the time, and yt-dlp follows them for
over a thousand sites. Cosmic only asks it where the files are (`--dump-single-json`). The bytes go
through `fetch`, so videos get the same connections, limits, retries and statistics as other files.

| The site offers | `fetch` uses |
| --- | --- |
| One file, or one each for picture and sound | `Transfer`, with parts like any file |
| HLS or DASH, many small pieces | `Pieces`: 8 at once, written in order, AES-128 unlocked |

- **YouTube sends large ranges slowly.** Measured: 0.9 MB/s for an open range, 3.1 MB/s for 10 MB at a
  time. yt-dlp reports this limit, and `Options.Most` keeps every request below it.
- **Some servers want to see the page's cookies and headers**, TikTok for example. yt-dlp gives them
  for each file, and they go to that server only.
- **Addresses expire.** On `403`, the page is read again and the download goes on with the new
  addresses. It stays with the formats it began, because YouTube does not offer the same every time.
- **Some files open later.** YouTube refuses a file for some seconds after its page was read, about as
  long as an advertisement would take. yt-dlp says from when each file is sent (`available_at`), and
  Cosmic waits for that before the first request.
- **Joining** copies picture and sound into one `.mp4` with FFmpeg. Nothing is converted, so nothing
  gets worse. It needs the space of the video a second time.
- **Quality** is the shorter side of the picture, so an upright video has the same names. If a video
  does not have the chosen one, the next lower one is taken. H.264 and AAC win over others at the same
  quality, and HEVC is only used when there is nothing else, because Windows does not play it as it is.
- **Lists** open into their videos, at most 500. Such a video is read when its
  download starts, or earlier when the person opens its own options, because that needs its qualities.
- **An unfinished video is a folder**, `name.cosmic`, with one file for each stream and
  `progress.json`. That note is written after the files are flushed, as for [crashes](#crashes-and-lost-power).
  A pause loses the pieces of a stream that are still on their way.

Links to well-known sites go straight to yt-dlp. For any other link that turns out to be a web page,
Cosmic asks yt-dlp too, and downloads the page itself when there is no video in it. The list of an HLS or DASH stream is
read as a video as well, wherever it is.

**The tools are not part of Cosmic.** On the first video link, the interface offers to get them from
their releases on GitHub: yt-dlp 24 MB, Deno 44 MB (yt-dlp needs it for YouTube) and FFmpeg 95 MB, unless
it is on the computer already. They go to `%LOCALAPPDATA%\Cosmic\tools`. The SHA-256 from the same
release must match. That finds damaged files, but would not help if a release itself was replaced.
yt-dlp is checked for a new version once a day when it is used, and a version that does not start never
replaces one that does. The programs run in a Windows job object, so they end with Cosmic, also after a crash.

**Signing in.** Some videos need an account, on Reddit nearly all. Cosmic never asks for a password. The
person can let yt-dlp read the sign-in of Firefox, or choose a `cookies.txt` file. Chrome and Edge lock
their cookies for other programs. yt-dlp writes to such a file, so it only gets a copy, which is deleted
after each page.

Checked with a real video each (`TestRealSites`, December 2026): YouTube, X, Instagram, Facebook, TikTok,
Dailymotion, SoundCloud, Pinterest, Bluesky, Bilibili, TED, Streamable, LinkedIn, Kick. Vimeo and Rumble
refused the connection of the development computer, and Reddit wants a sign-in.

## Browser extension

![From a click in the browser to a download in Cosmic](diagrams/engine-browser.svg)

The files are in [extension](../extension). There is nothing to build: Cosmic writes them to
`%LOCALAPPDATA%\Cosmic\browser` when the person presses Set up in Settings, Browsers. There is one
extension for all browsers. Those with the engine of Chrome share one copy, and those with the engine of Firefox share
another, which only has a few other lines in its `manifest.json`. `go run ./cmd/extension` packs both for the stores.

**Which browser.** The list is in [setup.go](../internal/browser/setup.go). Many browsers look for programs to talk to
where Chrome or Firefox does, so the registry cannot tell which of them the person has set up. Cosmic notes that in the
folder `chosen`. Many also call themselves Chrome, so Cosmic looks which program has started it.

**How they talk.** A browser cannot talk to a running program. It can only start one that is registered for it, send
one question, and read one answer (native messaging). That program is Cosmic itself. `main` sees from its arguments
that a browser started it, opens no window, passes the question to the running Cosmic through a Unix socket in the
same folder, and ends. If no Cosmic runs, it starts one in the tray first. There is no open port, so no web page can
reach Cosmic, and the registration names the extensions that may: the one
that Cosmic carries, and the same one from the store of Edge, which gave it another id.

**A caught download.** The browser waits with a new download until Cosmic has answered. Cosmic asks the server for
the same file, with the same cookies, referrer and browser name, and takes it only when that works. Links that
work once, the answer to a form, files made by the page itself, and everything Cosmic cannot get stay in the browser,
so nothing is lost. Firefox does not wait, so for a moment both have the file. Files under 1 MB are left alone,
because the browser is done with them before Cosmic is asked. The panel of the extension changes that size, and turns
catching off for everything or for one website.

**Links the person sends** come from the menu of a link, a picture, a video, a selection or a page, and from the panel,
which finds all files on a page. They open in the New download window.

**A video that is playing** gets a button, [player.js](../extension/player.js), which comes and goes like the controls of
a player. Behind most players is a stream: a list of pieces, in HLS or DASH. Three parts find it:

1. The script in the page sees which addresses the page has asked for, in the browser's own list of them. When the
   person presses the button, it reads those that can be streams, from the memory of the browser.
2. [streams.js](../extension/streams.js) picks one. A page also asks for the streams of advertisements, and for one of
   every quality. So it takes the list that leads to the others and is as long as the video.
3. Cosmic gets that address, the title, and the page when it is about this video. The page of a
   [known site](#video-sites) goes first, because it has more qualities, and new addresses when the old ones expire. In a
   feed, that is the post around the video. Everything else is read as a stream, asked for as the browser did.

Nothing is watched in the background, so this needs no permission to see the traffic of the browser. There is no button on
live streams, on protected videos (DRM), and on decoration without sound. The panel and the menu of the extension find
the same video. A list that a worker of the page has loaded is not seen, and then Cosmic gets the page.

**The small window** ([small.go](../internal/app/small.go), [SmallWindow.tsx](../frontend/src/SmallWindow.tsx)) shows
one link from a browser without opening the rest of Cosmic. It has three states in the same place:

1. New download, with the very form of the popup in Cosmic ([AddForm.tsx](../frontend/src/AddForm.tsx)).
2. Its progress, with Pause and Delete. The taskbar shows the percentage. Closing it only hides it.
3. Finished, or failed. The window comes back on top, also when it was closed or minimised, but it does not take the
   keyboard. It replaces the notification.

It is never seen empty or half done. What the server said when Cosmic checked the link goes along to the form
(`BrowserLink.info`), so nobody asks twice. The page of a hidden window draws nothing, so Cosmic shows the window
cloaked, which means that Windows keeps it invisible, tells the page (event `smallVisible`), and takes the cloak away
once the page has drawn itself (`SmallPainted`) or after 0.4 seconds.

It is only taller while there are files to choose from, or the first notice about torrents. The page says which height
it needs (`SizeSmall`), and Go moves the lower edge there with the same curve as the page. The list has no height of its
own in this window: it takes what comes free, so both always move together.

It follows only its own download (event `small`), never the whole list. The calendar to snooze fits in it too. The
button to open Cosmic moves on to the main window (event `reveal`), which opens the section and the group that the
download is in, scrolls to it and lights it up for a moment.
That also happens by itself when there is more than one file to choose from, or when the video tools are missing. At
most 8 are open at once. In Settings, Browsers it can be turned off, and then links open the main window.

**In the main window**, links wait in `app` until the page takes them, because Cosmic may have just been started.

In both, the next keys are ignored until the person stops typing ([holdKeys.ts](../frontend/src/holdKeys.ts)), because they were
meant for the browser. With Ask before downloading turned off, one file starts at once: the small window begins with
its progress, or a notification says so.

**Cookies** can hold a login. The extension only sends those of the website of the link. They stay in memory until the
download is added. Then they are saved with it, locked with DPAPI so that only this Windows user can open them, and
deleted when it is finished. They go to the website they belong to and nowhere else, also after a redirect. yt-dlp gets
them too, in a file that is deleted at once, but not for the known video sites: there, the person decides about the
[sign-in](#video-sites).

The extension asks for access to all websites, because a download can come from any of them. It reads a page only when
the person uses its menu, its panel or the button on a video.

| Checked with the real extension (December 2026) | |
| --- | --- |
| Edge 159, Chromium, Brave 1.102, Opera 142, Firefox 162, Zen 1.28, Floorp 12.21 | Work |
| Vivaldi 8.3, LibreWolf 162 | Work, once they no longer ask where to save each file. They ask before the extension hears of it |
| Chrome, Opera GX, Waterfox | Same engines and same places in the registry, not tried |

Browsers want the person to load the extension by hand while it is not in their stores. Firefox also forgets it when it
closes, until Mozilla has signed it.

For Mozilla, handing something to an app counts as collecting data, even when it stays on the computer. So the manifest
for Firefox names what Cosmic gets: the links, the page they are on, and the cookies for them. Firefox shows that when it
installs the extension, from version 140 on.

## Torrents

The protocol is the work of [anacrolix/torrent](https://github.com/anacrolix/torrent) (MPL-2.0), without its WebRTC
part. `internal/torrent` puts it behind the same `transfer` that files and videos have in
[job.go](../internal/engine/job.go), so the queue, pausing, snoozing, limits and groups know nothing about torrents.

**One link.** Everything is a magnet link in the end. A `.torrent` file, from the disk or from a website, is read, kept
as `%APPDATA%\Cosmic\torrents\<hash>.torrent`, and replaced by its magnet link. `source` in the
`LinkInfo` keeps the link to a `.torrent` file on a website, so that the person can choose the file itself, which is then
downloaded like any other. For a magnet link alone, others are asked for the list of files first. The question about a new download waits 45 seconds for that; a download that was added
without the list goes on looking (step `looking`).

**Choosing files.** `skip` has the numbers of the files that nobody wants, before and while it downloads. A piece can
belong to two files. What it holds of an unwanted one goes to a `rest` folder and is deleted at the end.

**On the disk.** An unfinished torrent is a folder `<name>.cosmic` with `files`, `rest`, and `pieces`, a note with one
character for each piece. A piece is only noted after its bytes were flushed, so a crash costs seconds and nothing has to
be compared again. The finished file or folder then moves to its place, as every other download does.

**Sharing.** While it downloads, Cosmic gives pieces to others, as everybody does. After that it goes on until they got
as much as the person did, until it is stopped, or not at all: Settings, Torrents. That has its own speed limit. Sharing
does not take a place in the queue and does not keep the computer awake.

**Privacy.** Others see the internet address of the person, and they are reached directly, because few proxies can do
that. The proxy of Cosmic is only used for trackers. The first torrent says so once (`knowsTorrents`).

**Windows.** Settings, Torrents writes the entries under `HKCU\Software\Classes` that let Windows offer Cosmic. Which
program really opens a link is only the choice of the person, in the settings of Windows. Links go to the running
Cosmic as arguments of a second start.

The client only runs while something needs it, and one minute longer.

## Files inside an archive

ZIP, 7z, RAR and ISO files say what is in them and where ([archive](../internal/archive)). `LookInside` reads only that:

| Format | Where the list is | What a chosen file needs |
| --- | --- | --- |
| ZIP | at the end | only its own bytes |
| 7z | at the end | its whole block, because the files in a block are packed as one |
| RAR | a header before each file, so it jumps from one to the next. Version 5 can have copies of them at the end | its own bytes, or in a solid file also those before it |
| ISO | in its folders: UDF first, then Rock Ridge, Joliet and the plain names | only its own bytes, which are not packed |

The reader begins with 128 KB at the end, or 32 KB elsewhere, and takes more each time when somebody reads on nearby. `Block`
and `Packed` of a file tell the interface what files need together. Nothing is guessed: the server has to send any part of the
file, and an archive with a password, in several volumes, packed in an unusual way, or that needs more than 1 GB of memory can
only be downloaded whole.

The packages [sevenzip](https://github.com/bodgit/sevenzip) and [rardecode](https://github.com/nwaples/rardecode) unpack. They
do not say where the bytes are, so Cosmic reads the headers of RAR files itself, and gets the places of the blocks in a 7z file
out of the private fields of the package. A test notices when a new version of it names them otherwise.

**The plan** is made once, when the download is added, and saved with it: the numbers of the chosen files, their paths, and the
stretches of the archive that are needed, with the list in it. Stretches less than 256 KB apart become one, because a
request costs time as well, and there are never more than 200.

**The download** is the usual one, with these stretches as its first parts. So connections, pauses, limits and `If-Range` work
as always. The unfinished file has the stretches one after another, without holes, so it is only as large as what is in it, on
every kind of drive.

**Unpacking** goes into `<name>.unpacking.cosmic`, which then moves to its place. Every file is compared with its checksum. ISO files have none.
Names from the archive are cleaned part by part, so none can leave the folder, and two that Windows cannot tell apart get a
number. When a finished folder is deleted, only the files that came from the archive go.

## Files on a website

`FindFiles` reads a page and collects its files ([grab](../internal/grab)): links to files, pictures in their largest size,
videos, sounds, and backgrounds. A link counts as a file by its ending, and as a page when it has none or one such as
`.html` or `.php`. A page about a file, such as `/wiki/File:Moon.jpg`, is a page. A link that turns out to be a file when it
is asked for becomes one.

| Depth | Reads |
| --- | --- |
| `page` | One page |
| `linked` | Also the pages it links to, at most 300 |
| `site` | Every page it can reach, at most 2,000 |

It stays on the same website, reads six pages at a time, and stops at 5,000 files. `robots.txt` is respected for every page
but the first, which the person asked for. Links that could change something, such as "log out" or "delete", are never
followed. Pages are read as text, so what a page only loads later with a program stays unknown.

Many servers send a picture only to somebody who comes from its page. So the engine remembers for each file which page it
was on, as it does for [links from browsers](#browser-extension). Another website only learns which website that was, and
cookies stay with the website they belong to.

The files take the place of the page in the New download window. The server is asked how large the first 200 are.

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
[cookies](#browser-extension) of a download that came from a browser.

## Between the interface and the engine

[types.ts](../frontend/src/backend/types.ts) is the contract. The Go service in
[service.go](../internal/app/service.go) offers the calls, and
[engine.ts](../frontend/src/backend/engine.ts) makes them.

| Interface | Go service | Note |
| --- | --- | --- |
| `getState` | `State() AppState` | Once, when the window opens |
| `onState` | event `changes`, `Sync() int64` | See below |
| `inspect` | `Inspect(ctx, url) (LinkInfo, error)` | Stops after 15 seconds, or 90 for a video page |
| `findFiles`, `stopFinding` | `FindFiles(ctx, url, depth)`, `StopFinding()` | One search at a time. Event `finding` says how far it is |
| `add` | `Add([]NewDownload, group) error` | With a name for the group, or none |
| `group`, `ungroup`, `editGroup` | `Group(ids, name)`, `Ungroup(ids)`, `EditGroup(id, changes)` | See [Groups](#groups) |
| `pause`, `resume` | `Pause(ids)`, `Resume(ids)` | Resume also retries failed ones |
| `snooze`, `startNow` | `Snooze(ids, at)`, `StartNow(ids)` | See [Snooze and queue](#snooze-and-queue) |
| `edit` | `Edit(ids, changes) error` | See [Changing a download](#changing-a-download). The interface edits one at a time |
| `remove` | `Remove(ids, deleteFiles)` | Waits until the file is closed |
| `open`, `showInFolder` | `Open(id)`, `ShowInFolder(id)` | Take an id, never a path |
| `updateSettings` | `UpdateSettings(changes)` | Applies to running downloads |
| `swarm`, `share` | `Swarm(id) Swarm`, `Share(ids, on)` | Files and people of a [torrent](#torrents), asked each second while its details are open |
| `readTorrent` | `ReadTorrent(content) LinkInfo` | A `.torrent` file that was dropped or opened |
| `torrentApp`, `setTorrentApp`, `chooseTorrentApp` | `TorrentApp()`, `SetTorrentApp(on)`, `ChooseTorrentApp()` | What Windows does with torrents |
| `getStats` | `History(days) History` | The rows of `files` and `hours`. [stats.ts](../frontend/src/backend/stats.ts) sums them up |
| `clearStats` | `ClearHistory() error` | |
| `installTools` | `InstallTools()` | Returns at once, the progress comes with the changes |
| `siteIcon` | `SiteIcon(ctx, link, ask) string` | See website icons below |
| `onLinks` | event `links`, `TakeLinks() []BrowserLink` | Links from the [browser extension](#browser-extension) |
| `small`, `onSmall`, `smallReady`, `onSmallVisible`, `sizeSmall`, `addFromSmall`, `openInCosmic` | `Small(key)`, event `small`, `SmallReady(key)`, event `smallVisible` and `SmallPainted(key)`, `SizeSmall(key, height, still)`, `AddFromSmall(key, NewDownload)`, `OpenInCosmic(key, links)` | For one small window |
| `onReveal` | event `reveal` | The main window shows this download |
| `browsers`, `onBrowsers` | `Browsers() []Browser`, event `browsers` | The event comes when an extension speaks |
| `setUpBrowser`, `disconnectBrowser`, `showExtension` | `SetUpBrowser(id)`, `DisconnectBrowser(id)`, `ShowExtension(id)` | |

The engine reports changes as they happen. `app` collects them and sends at most 4 events a second,
each with only the downloads that changed and a running number. A small adapter in the interface
([changes.ts](../frontend/src/backend/changes.ts)) merges them into the state it already has. If a
number is missing, it asks for the whole state. While the window is hidden, nothing is sent, and when
it opens it asks once. After each call the interface asks `Sync` for the last number and waits until it has
that change, so it never reads a long list again just to be sure.

Selecting, sorting and filtering happen in the interface alone. The engine only gets the ids.

**Long lists.** The interface holds the facts of all downloads, but draws only one page of 100 lines
([lines.ts](../frontend/src/lines.ts)), and a line is drawn again only when its download changes. Measured
in the app with 10,000 finished files: the list is there about 0.8 seconds after the start.

**Motion.** What enters, moves or leaves the list is animated with `transform` and `opacity` only
([useListMotion.ts](../frontend/src/useListMotion.ts)), because the graphics card does those without a new
layout. Each change moves in its own way: icons fly between the list and the icon view, a group or a
section closes like a shutter and opens the same way in reverse, pages slide to the side, and another view
fades in as a whole. Times and curves are shared through
[motion.ts](../frontend/src/motion.ts) and the variables at the top of `styles.css`. Windows can turn
animations off, and then Cosmic has none.

**Messages** about something that went wrong appear in the same place as "Link copied"
([Toast.tsx](../frontend/src/Toast.tsx)), also above an open dialog, and go away on their own. Only what is wrong
with one download stays, on its own line.

**Buttons** for a whole list or a selection never come and go. One with nothing to do is dimmed, and its tooltip
says why. Whatever removes something asks first ([RemoveDialog.tsx](../frontend/src/RemoveDialog.tsx)).

**One layout.** Every page uses the width `--page` and starts its text at `--inset`, both at the top of
`styles.css`, so the first card, the toolbar, the rows and the settings share their edges. All lists of choices are
the same menu ([Select.tsx](../frontend/src/Select.tsx)). Fields that are not always needed are an icon that opens
into the field ([SwipeField.tsx](../frontend/src/SwipeField.tsx)).

**Opening files** goes straight to `ShellExecuteW`. The usual way with `rundll32` does nothing, and reports
no error, when a name has characters outside the code page of the computer, such as Arabic or an emoji.

**Website icons.** The logos of 87 well-known sites are built into the app
([sites.ts](../frontend/src/sites.ts)). For any other site, Cosmic reads the icon that its front page names, or
`/favicon.ico`, and then tries the main domain, because servers that only hold files often have none. It asks
only the site itself, never an icon service that would learn what is downloaded. The answer stays in
`%LOCALAPPDATA%\Cosmic\icons`, an icon for 60 days and "has none" for 7, so showing a list again asks nobody.
Without an icon, the site gets a globe, as in a browser. A link that was only copied, not added, never
makes Cosmic contact the site. Addresses without a name, such as a router at home, are not asked.

`frontend/src/backend/index.ts` takes the engine in the desktop app and the simulator in a browser.

## Safety

- Only `http` and `https`. A redirect from `https` to `http` is refused.
- The server suggests the file name, so it is treated as hostile: no folders, no control characters,
  no names Windows reserves such as `CON`, no trailing dots, at most 200 characters.
- What yt-dlp and FFmpeg get from strangers stays harmless: a link comes after `--`, so it cannot be an
  option, their own settings files are ignored, and FFmpeg may only open the files it was given.
- Finished files get the Windows "from the internet" mark (`Zone.Identifier`), so SmartScreen and
  Office protect the person as they do with a browser.
- Every finished file is [checked](#security-check) by the antivirus, for its type and for its publisher, and Cosmic does not
  open one that is dangerous.
- Only the extension with the right id may start Cosmic from a browser, and Cosmic takes only web links from it.
- Certificates are always checked. There is no switch to turn that off.
- Nothing from the internet is ever shown in the app window.

## Tests

`go test ./internal/...` runs everything. It covers:

- **A bad server on purpose.** It ignores ranges, drops connections, stalls, refuses extra
  connections in four ways, changes the file halfway, or gives every connection another `ETag`. Every
  download must end with the right SHA-256, or with a clear failure.
- **Kill test.** A separate process downloads and is killed at random moments, again and again. The
  finished file must be right.
- **A fake video site.** The test program plays yt-dlp and FFmpeg, and the site lets addresses expire,
  changes its formats and streams in pieces. `COSMIC_TOOLS=<folder of the tools> go test -run RealSites -v
  ./internal/video` downloads from the real sites.
- **Torrents.** Several clients on the same computer exchange real torrents, with some files left out, after a pause, and
  while sharing. Nothing leaves the computer.
- **The extension.** `node --test "extension/*.test.js"` checks what it catches, and which stream belongs to a video. The
  Go tests play the browser.
- **The security check.** Files that pretend to be something else, a changed program, many checks at once, and threads that
  other parts of Windows have used. The engine tests replace the check, so they do not wake the antivirus.
- **Race detector** (`-race`, needs gcc), because splitting is where the risk is.

`go test -run xxx -bench . ./internal/fetch` downloads 512 MB from the same computer. On the development
computer that reached 1,440 MB/s with one connection and 2,230 MB/s with four, so the internet is the
limit and not Cosmic. In the window, 40 MB/s over 8 connections used about 5 % of one processor core.

## Installer and updates

`wails3 package` makes `bin/Cosmic-<version>-setup.exe` from `build/windows/nsis/project.nsi`. It installs for one
person, in `%LOCALAPPDATA%\Programs\Cosmic`, so it never asks for an administrator. That is also why Cosmic can
replace itself.

**Installing over a running Cosmic.** The installer starts `cosmic … --quit`. The Cosmic that is open gets that
message, saves its work and ends. The installer waits until the file is free, writes the new program next to the old
one, and only then swaps them.

**Uninstalling.** `--uninstall` takes Cosmic out of the browsers, out of the start of Windows and out of the programs
for torrents. The list, the settings and the history stay unless the person ticks a box. Downloaded files always stay,
and so does everything in the folder of the program that the installer did not put there.

**Updates** (`internal/update`). An installed Cosmic reads one small file, `latest.json`, half a minute after its start
and then twice a day. The request says which version asks, and nothing else.

- The file has the version, the address, the size, the SHA-256 and what is new, and an ed25519 signature of exactly
  that text. Cosmic only believes the key that was built into it. Someone who gets into the server or the connection
  cannot replace the program.
- The installer is downloaded to `%LOCALAPPDATA%\Cosmic\update`, compared with the SHA-256, and compared again just
  before it starts.
- It is installed when the person quits Cosmic in the menu next to the clock, or at once with **Restart now**. A
  shutdown of Windows leaves it for later.
- A copy that was not installed never looks for updates. It has no `uninstall.exe` next to it.

The private key is a file outside of the project. Whoever has it can replace Cosmic on every computer, and without it
nobody gets updates any more.

## Later sources

FTP and SFTP can read from any offset. They fit below the splitting code, as another way to open a
range of a file.

## Not done yet

1. Benchmarks against aria2 and IDM, on a server with a limit per connection and on a far one. The
   goal is to be at least as fast as the best of them everywhere.
2. A certificate for the installer. Without one, Windows warns about it the first time.
3. A place for the updates. Until `internal/update/feed.json` has an address and a key, Cosmic does not look for any.
4. A sign-in window for video sites, so that nobody needs Firefox or a `cookies.txt` file.
5. The browser extension in the stores of Chrome, Edge and Firefox.
