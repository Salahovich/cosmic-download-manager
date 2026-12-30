# The interface

How the interface talks to the engine, and the rules it is built by. The [overview](architecture.md) shows the parts.

[backend/types](../frontend/src/backend/types) is the contract. The Go service in
[service.go](../internal/app/service.go) offers the calls, and
[engine.ts](../frontend/src/backend/engine.ts) makes them.

| Interface | Go service | Note |
| --- | --- | --- |
| `getState` | `State() AppState` | Once, when the window opens |
| `onState` | event `changes`, `Sync() int64` | See below |
| `inspect` | `Inspect(ctx, url) (LinkInfo, error)` | Stops after 15 seconds, or 90 for a video page |
| `findFiles`, `stopFinding` | `FindFiles(ctx, url, depth)`, `StopFinding()` | One search at a time. Event `finding` says how far it is |
| `add` | `Add([]NewDownload, group) error` | With a name for the group, or none |
| `group`, `ungroup`, `editGroup` | `Group(ids, name)`, `Ungroup(ids)`, `EditGroup(id, changes)` | See [Groups](engine.md#groups) |
| `pause`, `resume` | `Pause(ids)`, `Resume(ids)` | Resume also retries failed ones |
| `snooze`, `startNow` | `Snooze(ids, at)`, `StartNow(ids)` | See [Snooze and queue](engine.md#snooze-and-queue) |
| `edit` | `Edit(ids, changes) error` | See [Changing a download](engine.md#changing-a-download). The interface edits one at a time |
| `remove` | `Remove(ids, deleteFiles)` | Waits until the file is closed |
| `open`, `showInFolder` | `Open(id)`, `ShowInFolder(id)` | Take an id, never a path |
| `updateSettings` | `UpdateSettings(changes)` | Applies to running downloads |
| `swarm`, `share` | `Swarm(id, blocks) Swarm`, `Share(ids, on)` | Files, people and blocks of a [torrent](sources.md#torrents), asked each second while its details are open |
| `readTorrent` | `ReadTorrent(content) LinkInfo` | A `.torrent` file that was dropped or opened |
| `torrentApp`, `setTorrentApp`, `chooseTorrentApp` | `TorrentApp()`, `SetTorrentApp(on)`, `ChooseTorrentApp()` | What Windows does with torrents |
| `getStats` | `History(days) History` | The rows of `files` and `hours`. [stats.ts](../frontend/src/backend/stats.ts) sums them up |
| `clearStats` | `ClearHistory() error` | |
| `installTools` | `InstallTools()` | Returns at once, the progress comes with the changes |
| `siteIcon` | `SiteIcon(ctx, link, ask) string` | See website icons below |
| `onLinks` | event `links`, `TakeLinks() []BrowserLink` | Links from the [browser extension](browser-extension.md) |
| `small`, `onSmall`, `smallReady`, `onSmallVisible`, `sizeSmall`, `addFromSmall`, `openInCosmic` | `Small(key)`, event `small`, `SmallReady(key)`, event `smallVisible` and `SmallPainted(key)`, `SizeSmall(key, height, still)`, `AddFromSmall(key, NewDownload)`, `OpenInCosmic(key, links)` | For one small window |
| `onReveal` | event `reveal` | The main window shows this download |
| `browsers`, `onBrowsers` | `Browsers() []Browser`, event `browsers` | The event comes when an extension speaks |
| `setUpBrowser`, `disconnectBrowser`, `showExtension` | `SetUpBrowser(id)`, `DisconnectBrowser(id)`, `ShowExtension(id)` | |
| `agents`, `onAgents` | `Agents() AgentsState`, event `agents` | Apps with [AI agents](agents.md), and what agents did |
| `setUpAgent`, `disconnectAgent` | `SetUpAgent(id)`, `DisconnectAgent(id)` | |
| `declined` | `Declined(questions)` | The person closed the form with links from agents |

The engine reports changes as they happen. `app` collects them and sends at most 4 events a second,
each with only the downloads that changed and a running number. A small adapter in the interface
([changes.ts](../frontend/src/backend/changes.ts)) merges them into the state it already has. If a
number is missing, it asks for the whole state. While the window is hidden, nothing is sent, and when
it opens it asks once. After each call the interface asks `Sync` for the last number and waits until it has
that change, so it never reads a long list again just to be sure.

Selecting, sorting and filtering happen in the interface alone. The engine only gets the ids.

**Long lists.** The interface holds the facts of all downloads, but draws only one page of 100 lines
([lines.ts](../frontend/src/lib/lines.ts)), and a line is drawn again only when its download changes. Measured
in the app with 10,000 finished files: the list is there about 0.8 seconds after the start.

**Motion.** What enters, moves or leaves the list is animated with `transform` and `opacity` only
([useListMotion.ts](../frontend/src/downloads/useListMotion.ts)), because the graphics card does those without a new
layout. Each change moves in its own way: icons fly between the list and the icon view, a group or a
section closes like a shutter and opens the same way in reverse, pages slide to the side, and another view
fades in as a whole. Times and curves are shared through
[motion.ts](../frontend/src/lib/motion.ts) and the variables in `styles/base.css`. Windows can turn
animations off, and then Cosmic has none.

**Themes.** All colours are variables. [base.css](../frontend/src/styles/base.css) has the usual ones, and
[themes.css](../frontend/src/styles/themes.css) has the same list for each other theme (`data-palette`), with one colour
for light and one for dark. A [test](../frontend/src/lib/palettes.test.ts) checks that a theme is complete and that its text
can be read. Blue for a fast and red for a slow connection mean something, so no theme changes them. The page remembers
the last look by itself, so it does not begin in other colours while the engine starts. For the small window, Go
has the first colour in [look.go](../internal/app/look.go).

**Languages.** The English text in the code is the key of its translation, so English needs no list and a missing text
stays readable. The Arabic lists are in [internal/lang/ar](../internal/lang/ar): one for the interface, and one for what
the engine says, which Go also uses for notifications and the tray menu. The engine always speaks English, because agents
and the log read it too. Its sentences are translated where they are shown, so an old failure follows the language as
well. A page keeps one language from its beginning to its end, and another choice loads it again at the same place.
[lang.ts](../frontend/src/lib/lang.ts) also chooses the form that Arabic has for each number and keeps names, links and
sizes in their own direction. Tests on both sides fail when a text has no Arabic one.

In Arabic the whole layout is mirrored. The styles only say start and end, and what moves sideways follows `--way`. Charts
still go from left to right.

**The parts of a file** ([Parts.tsx](../frontend/src/downloads/Parts.tsx)) have two views, and the choice is a setting for
all downloads. Blocks show how much of the file is there and where. The line with its list compares connections. A
block is an equal slice of the file, not a connection, so their number depends on the width of the window and
not on the size ([blocks.ts](../frontend/src/lib/blocks.ts)). It has the colour of the stretch that its middle is in. Both
views tell what is under the pointer by its place in the file, because stretches are split and joined while it rests.

A torrent has blocks too ([TorrentBlocks.tsx](../frontend/src/downloads/TorrentBlocks.tsx)), but no connections to
compare: its pieces come in no order and from many people. So a block says whether it is there, arriving, missing at
everybody who is connected, or not wanted, and the pointer lights up the whole file. The engine cuts the torrent into as
many blocks as the window has room for ([blocks.go](../internal/torrent/blocks.go)), so the list of pieces, which can have
tens of thousands, never leaves it.

**The security check** is part of the state of a download, so it is under the state at the right end of a row. The
speed and the time keep their columns.

**Messages** about something that went wrong appear in the same place as "Link copied"
([Toast.tsx](../frontend/src/ui/Toast.tsx)), also above an open dialog, and go away on their own. Only what is wrong
with one download stays, on its own line.

**Buttons** for a whole list or a selection never come and go. One with nothing to do is dimmed, and its tooltip
says why. Whatever removes something asks first ([RemoveDialog.tsx](../frontend/src/downloads/dialogs/RemoveDialog.tsx)).

**One layout.** Every page uses the width `--page` and starts its text at `--inset`, both in
`styles/base.css`, so the first card, the toolbar, the rows and the settings share their edges. All lists of choices are
the same menu ([Select.tsx](../frontend/src/ui/Select.tsx)). Fields that are not always needed are an icon that opens
into the field ([SwipeField.tsx](../frontend/src/ui/SwipeField.tsx)).

**Opening files** goes straight to `ShellExecuteW`. The usual way with `rundll32` does nothing, and reports
no error, when a name has characters outside the code page of the computer, such as Arabic or an emoji.

**Website icons.** The logos of 87 well-known sites are built into the app
([sites.ts](../frontend/src/lib/sites.ts)). For any other site, Cosmic reads the icon that its front page names, or
`/favicon.ico`, and then tries the main domain, because servers that only hold files often have none. It asks
only the site itself, never an icon service that would learn what is downloaded. The answer stays in
`%LOCALAPPDATA%\Cosmic\icons`, an icon for 60 days and "has none" for 7, so showing a list again asks nobody.
Without an icon, the site gets a globe, as in a browser. A link that was only copied, not added, never
makes Cosmic contact the site. Addresses without a name, such as a router at home, are not asked.

[backend/index.ts](../frontend/src/backend/index.ts) takes the engine in the desktop app and the simulator in a browser.
