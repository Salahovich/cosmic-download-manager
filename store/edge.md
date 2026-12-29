# Edge Add-ons

What to enter at [Partner Center](https://partner.microsoft.com/dashboard/microsoftedge/overview). The images are in
[images](images), the package comes from `go run ./cmd/extension` (`bin/cosmic-extension-chromium.zip`).

**Before you press Publish:**

1. Cosmic itself can be downloaded by anyone. The extension does nothing without it, and a tester has to try it.
2. [privacy.html](privacy.html) is on a public address.
3. The id that Edge gives the extension is in `allowed_origins` (`internal/browser/setup.go`), and the Cosmic of point 1
   has it. Otherwise Cosmic refuses the extension from the store. The id (CRX ID) is on the page Extension overview.

## Availability

Visibility: Public. Markets: all.

## Properties

Category: Productivity. Mature content: no.

## Privacy

**Single purpose**

> Hands downloads from the browser to Cosmic, a download manager for Windows on the same computer.

**Permissions**

| Permission        | Why                                                                                                      |
| ----------------- | -------------------------------------------------------------------------------------------------------- |
| `downloads`       | Notices a new download, asks Cosmic whether it takes it, and then cancels it in the browser.             |
| `contextMenus`    | Adds "Download with Cosmic" to the menu of links, pictures, videos, selections and pages.                |
| `cookies`         | Reads the cookies for the link of a download, so that Cosmic can get files behind a sign-in.             |
| `nativeMessaging` | Talks to Cosmic on the same computer. This is the only place the extension sends anything.               |
| `storage`         | Keeps the settings: catching on or off, the smallest size, and the websites to leave alone.              |
| `scripting`       | Finds the links in a page when the person opens the panel or uses the menu for selected links.           |
| `activeTab`       | Reads the address and the links of the open page when the person opens the panel or uses the menu.       |
| Host permissions  | A download can come from any website. Cookies for its link can only be read with access to that website. |

**Remote code:** No, I am not using remote code.

**Data usage:** Authentication information, Web history, Website content, and User activity if it is in the list. Then tick
all statements below it. They are true: nothing is sold, used for something else, or used for credit.

**Privacy policy:** the public address of `privacy.html`.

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
> • Lists the files on a page: click Cosmic in the toolbar and choose what you want.
> • Adds "Download with Cosmic" to the right-click menu of links, pictures, videos and selected text.
> • Steps aside: if the website does not let Cosmic have a file, your browser downloads it as always.
>
> YOU DECIDE
> Turn catching off for everything or for one website, and choose how large a file must be before Cosmic takes it.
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

Replace the link first.

> The extension needs the Cosmic app for Windows: LINK TO COSMIC
>
> 1. Install and open Cosmic. Go to Settings, Browsers, and press Set up next to Microsoft Edge.
> 2. Click Cosmic in the toolbar of Edge. The panel says Connected.
> 3. Download any file over 1 MB. A small window of Cosmic opens. Press Download.
> 4. Right-click a link and choose Download with Cosmic.
>
> The extension talks only to the app, through native messaging (com.salahovich.cosmic). No account is needed. The code
> is not minified.
