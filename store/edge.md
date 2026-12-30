# Edge Add-ons

What to enter at [Partner Center](https://partner.microsoft.com/dashboard/microsoftedge/overview). The images are in
[images](images), the package comes from `go run ./cmd/extension` (`bin/cosmic-extension-chromium.zip`).

**Before you press Publish:**

1. Cosmic itself can be downloaded by anyone. The extension does nothing without it, and a tester has to try it.
2. [privacy.html](privacy.html) is on a public address. The website has it:
   <https://salahovich.github.io/cosmic-download-manager/privacy.html>
3. The Cosmic of point 1 knows the id that Edge gave the extension (`EdgeID` in `extension/extension.go`, CRX ID on the
   page Extension overview). Older ones refuse the extension from the store.

## Availability

Visibility: Public. Markets: all.

## Properties

Category: Productivity. Mature content: no.

## Privacy

**Single purpose**

> Hands downloads from the browser to Cosmic, a download manager for Windows on the same computer.

**Permissions**

| Permission        | Why                                                                                                                                                                                                |
| ----------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `downloads`       | Needed to notice a new download, ask Cosmic whether it takes it over, and then cancel it in the browser, so that the file is not downloaded twice.                                                 |
| `contextMenus`    | Adds "Download with Cosmic" to the right-click menu of links, pictures, videos, selected text and pages, so that people can send one to Cosmic.                                                    |
| `cookies`         | Reads the cookies for the link of a download that is handed to Cosmic. Without them, files behind a sign-in cannot be downloaded. They go only to the Cosmic app on the same computer.             |
| `nativeMessaging` | Talks to the Cosmic app on the same computer, which does the downloading. This is the core of the extension and the only place it sends data to.                                                   |
| `storage`         | Saves the settings of the extension: catching downloads on or off, the smallest file size, and the websites to leave alone.                                                                        |
| `scripting`       | Finds the links and the playing video in the open page when the person opens the panel of the extension, or uses its menu. The script is part of the package and only reads the page.            |
| Host permissions  | A download can start on any website, so the list cannot be shorter. The access is used to read the cookies for the link of a download, and the links of a page when the person asks for its files. A small script shows a button on a video that is playing, on any website. |

**Remote code:** No, I am not using remote code.

**Data usage:** Authentication information, Web history and Website content. Not User activity, which Edge describes
as clicks, scrolling and keys. Then tick all statements below it. They are true: nothing is sold, used for something else, or used for credit.

**Privacy policy:** <https://salahovich.github.io/cosmic-download-manager/privacy.html>

## Store listing

Logo: `logo.png`. Small promotional tile: `tile.png`. Screenshots: the three with a number.

**Description**

> Cosmic is a fast download manager for Windows. This extension connects your browser to it.
>
> You need the Cosmic app on your computer. Without it, the extension does nothing and your browser downloads as always.
>
> WHAT IT DOES
> • Catches downloads: when you start a download, Cosmic takes over and gets the file over several connections at once.
> • Works behind a sign-in: Cosmic gets the file the same way your browser would.
> • Puts a button on a video that is playing: one click sends it to Cosmic. Protected videos (DRM) are left alone.
> • Lists the files on a page: click Cosmic in the toolbar and choose what you want.
> • Adds "Download with Cosmic" to the right-click menu of links, pictures, videos and selected text.
> • Steps aside: if the website does not let Cosmic have a file, your browser downloads it as always.
>
> YOU DECIDE
> Turn catching or the button on videos off, for everything or for one website, and choose how large a file must be before Cosmic takes it.
>
> YOUR DATA
> The extension hands the link, the page it is on, and the cookies for that link to Cosmic on your own computer. It sends
> nothing to us. Cosmic encrypts the cookies and deletes them when the download is finished.
>
> HOW TO START
>
> 1. Install and open Cosmic.
> 2. Go to Settings, Browsers, and press Set up next to your browser.
> 3. Start a download.

**Search terms:** download manager, downloader, fast download, batch download, resume download

## Notes for certification

> The extension needs the Cosmic app for Windows: https://github.com/Salahovich/cosmic-download-manager/releases/latest
>
> 1. Install and open Cosmic. Go to Settings, Browsers, and press Set up next to Microsoft Edge.
> 2. Click Cosmic in the toolbar of Edge. The panel says Connected.
> 3. Download any file over 1 MB. A small window of Cosmic opens. Press Download.
> 4. Right-click a link and choose Download with Cosmic.
> 5. Play a video, for example on w3schools.com/html/html5_video.asp, and press Download video on it.
>
> The extension talks only to the app, through native messaging (com.salahovich.cosmic). No account is needed. The code
> is not minified.
