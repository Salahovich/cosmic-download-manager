# How a download runs

What happens to one download, from the click to the finished file. The [overview](architecture.md) shows the parts.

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
[backend/types](../frontend/src/backend/types) asks.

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
