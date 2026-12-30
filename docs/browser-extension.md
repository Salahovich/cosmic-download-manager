# Browser extension

How downloads get from the browser to Cosmic. The [overview](architecture.md) shows the parts.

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
   [known site](sources.md#video-sites) goes first, because it has more qualities, and new addresses when the old ones expire. In a
   feed, that is the post around the video. Everything else is read as a stream, asked for as the browser did.

Nothing is watched in the background, so this needs no permission to see the traffic of the browser. There is no button on
live streams, on protected videos (DRM), and on decoration without sound. The panel and the menu of the extension find
the same video. A list that a worker of the page has loaded is not seen, and then Cosmic gets the page.

**The small window** ([small.go](../internal/app/small.go), [SmallWindow.tsx](../frontend/src/small/SmallWindow.tsx)) shows
one link from a browser without opening the rest of Cosmic. It has three states in the same place:

1. New download, with the very form of the popup in Cosmic ([AddForm.tsx](../frontend/src/add/AddForm.tsx)).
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

In both, the next keys are ignored until the person stops typing ([holdKeys.ts](../frontend/src/lib/holdKeys.ts)), because they were
meant for the browser. With Ask before downloading turned off, one file starts at once: the small window begins with
its progress, or a notification says so.

**Cookies** can hold a login. The extension only sends those of the website of the link. They stay in memory until the
download is added. Then they are saved with it, locked with DPAPI so that only this Windows user can open them, and
deleted when it is finished. They go to the website they belong to and nowhere else, also after a redirect. yt-dlp gets
them too, in a file that is deleted at once, but not for the known video sites: there, the person decides about the
[sign-in](sources.md#video-sites).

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
