# Tests, installer and updates

How Cosmic is checked and how it gets to people. The [overview](architecture.md) shows the parts.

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
- **AI agents.** A client of the protocol plays the agent and the test plays the person. Another test adds Cosmic to settings
  files with comments, with other servers and with mistakes in them.
- **The security check.** Files that pretend to be something else, a changed program, many checks at once, and threads that
  other parts of Windows have used. The engine tests replace the check, so they do not wake the antivirus.
- **The structure.** No file is too long, the engine does not know the window, and the folders of the interface only use
  those below them.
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
one, and only then swaps them. Apps with [AI agents](agents.md) keep a Cosmic of their own open, which does not end for that. Then
the old program only gets another name, and the next update deletes it.

**Uninstalling.** `--uninstall` takes Cosmic out of the browsers and the apps with AI agents, out of the start of Windows and out of the programs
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

The private key is a file outside of the project, and the secret `COSMIC_UPDATE_KEY` on GitHub has the same text. Whoever has
it can replace Cosmic on every computer, and without it nobody gets updates any more. `go run ./cmd/release key <file>` made
it, and wrote the public half to `internal/update/feed.json`.

## Releases

Three workflows in [.github/workflows](../.github/workflows) run on GitHub:

| Workflow | When | Does |
| --- | --- | --- |
| Checks | For a pull request, and as the first part of a release | Tests the interface, the extension and the engine, and builds the website and the installer |
| Release | After each change of `master` | Publishes the version in `frontend/package.json` if it is not out yet |
| Website | After a change of the website or the interface, and after a release | Puts `site` on GitHub Pages |

- **What was tested is what gets published.** The release takes the installer that the checks have built from the same commit.
- **Only the last job can publish.** It alone may write releases and read the key, in the environment `release`. The jobs
  that run tests and packages of other people have neither. Actions are pinned to a commit.
- **A release is complete or not there.** GitHub keeps it as a draft until the installer, the two packages of the extension and
  `latest.json` are uploaded. The address in `feed.json` always leads to the `latest.json` of the newest one.
- **Without the key** the first version is published with a warning, because nobody waits for an update yet. Every later one
  stops there.
- **Where a file comes from** can be checked: `gh attestation verify <file> --repo Salahovich/cosmic-download-manager`.

**Rules of `master`.** Changes only come through a pull request whose five checks have passed. Nobody can delete the branch or
rewrite its history, the owner included. The rules are in [.github/rulesets/master.json](../.github/rulesets/master.json). GitHub does
not read that file by itself: after a change, import it under Settings, Rules. The checks are named there, so a new name in
`checks.yml` has to be changed in both places.

## The website

[site](../site) is plain HTML, CSS and JavaScript. `site/build.mjs` adds the interface of Cosmic, which runs in a browser with
made-up downloads, so the demo and the small window on the page are always the real ones. `?demo` makes them dark and ready to
use. The meteors at the top follow the rules of the engine: a connection that is done takes over half of what the slowest
one has left.
