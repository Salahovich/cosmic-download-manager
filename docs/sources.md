# Where downloads come from

Everything that is not one plain file behind a link. The [overview](architecture.md) shows the parts.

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
  `progress.json`. That note is written after the files are flushed, as for [crashes](engine.md#crashes-and-lost-power).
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
was on, as it does for [links from browsers](browser-extension.md). Another website only learns which website that was, and
cookies stay with the website they belong to.

The files take the place of the page in the New download window. The server is asked how large the first 200 are.
