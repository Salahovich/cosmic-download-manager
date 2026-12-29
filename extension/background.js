import {
  baseName,
  browserOf,
  cleanLinks,
  DEFAULTS,
  fileLinks,
  hostOf,
  isWeb,
  referrerFor,
  shouldCatch,
} from './rules.js'

/** The name under which Cosmic has registered itself. */
const HOST = 'com.salahovich.cosmic'
const BROWSER = browserOf(navigator.userAgent, navigator.userAgentData?.brands)

/** Starts Cosmic when needed, except for a status. Rejects when it is not set up. */
const tell = (type, more) => chrome.runtime.sendNativeMessage(HOST, { type, browser: BROWSER, ...more })

const settings = () => chrome.storage.local.get(DEFAULTS)

/** How the browser itself would ask for this link. */
async function accessTo(links, referrer) {
  const cookies = new Map()
  for (const url of new Set(links.filter(isWeb))) {
    for (const { name, value, domain, path, secure, hostOnly } of await chrome.cookies.getAll({ url })) {
      cookies.set(`${name} ${domain} ${path}`, { name, value, domain, path, secure, hostOnly })
    }
  }
  return { referrer, agent: navigator.userAgent, cookies: [...cookies.values()] }
}

/** Sends links that the person has asked for. */
async function send(links, page) {
  const wanted = cleanLinks(links).slice(0, 500)
  if (!wanted.length) throw new Error('There are no links in it.')
  const reply = await tell('add', {
    links: await Promise.all(
      wanted.map(async ({ url }) => ({ url, access: await accessTo([url], referrerFor(url, page)) })),
    ),
  })
  if (!reply?.ok) throw new Error(reply?.reason || 'Cosmic did not take it.')
}

/** Offers Cosmic what the browser is about to download. Resolves to whether it took it. */
async function offer(item) {
  const page = item.referrer || ''
  const wanted = await settings()
  if (!shouldCatch(item, page, wanted)) return false
  const url = item.finalUrl || item.url
  try {
    const reply = await tell('offer', {
      links: [
        {
          url,
          name: baseName(item.filename),
          type: item.mime || '',
          size: Math.max(0, item.fileSize > 0 ? item.fileSize : (item.totalBytes ?? 0)),
          // Firefox does not know the size yet, but Cosmic will.
          least: wanted.smallest,
          access: await accessTo([item.url, url], page),
        },
      ],
    })
    return Boolean(reply?.taken)
  } catch {
    // Without Cosmic, the browser downloads as always.
    return false
  }
}

async function dropFromBrowser(id) {
  await chrome.downloads.cancel(id).catch(() => {})
  await chrome.downloads.erase({ id }).catch(() => {})
}

if (chrome.downloads.onDeterminingFilename) {
  // The browser waits with the file until it has a name.
  chrome.downloads.onDeterminingFilename.addListener((item, suggest) => {
    offer(item).then((taken) => {
      if (taken) void dropFromBrowser(item.id)
      else suggest()
    })
    return true
  })
} else {
  // Firefox does not wait, so for a moment both have it.
  chrome.downloads.onCreated.addListener(async (item) => {
    if (!(await offer(item))) return
    await chrome.downloads.cancel(item.id).catch(() => {})
    await chrome.downloads.removeFile(item.id).catch(() => {})
    await chrome.downloads.erase({ id: item.id }).catch(() => {})
  })
}

/** Runs in the page. Gives its links, or only those in the selection. */
function linksInPage(selected) {
  const selection = getSelection()
  const inside = (node) => !selected || (selection && selection.containsNode(node, true))
  const found = [...document.querySelectorAll('a[href]')]
    .filter(inside)
    .map((link) => ({ url: link.href, download: link.hasAttribute('download') }))
  if (selected) {
    const written = String(selection ?? '').match(/https?:\/\/[^\s<>"'`]+/g) ?? []
    return [...found, ...written.map((url) => ({ url }))]
  }
  const media = [...document.querySelectorAll('video[src], audio[src], source[src]')]
  return [...found, ...media.map(({ src }) => ({ url: src, download: true }))]
}

async function readLinks(tabId, selected) {
  const frames = await chrome.scripting.executeScript({
    target: { tabId, allFrames: true },
    func: linksInPage,
    args: [selected],
  })
  return frames.flatMap(({ result }) => result ?? [])
}

const MENU = {
  link: { title: 'Download with Cosmic', contexts: ['link'] },
  media: { title: 'Download with Cosmic', contexts: ['image', 'video', 'audio'] },
  selection: { title: 'Download selected links with Cosmic', contexts: ['selection'] },
  page: { title: 'Download this page or video with Cosmic', contexts: ['page'] },
}

chrome.runtime.onInstalled.addListener(() => {
  chrome.contextMenus.removeAll(() => {
    for (const [id, entry] of Object.entries(MENU)) {
      chrome.contextMenus.create({ id, documentUrlPatterns: ['http://*/*', 'https://*/*'], ...entry })
    }
  })
  hello()
})
chrome.runtime.onStartup.addListener(hello)

/** Cosmic shows in its settings which browsers are connected. */
function hello() {
  tell('hello').catch(() => {})
}

chrome.contextMenus.onClicked.addListener(async ({ menuItemId, linkUrl, srcUrl, pageUrl }, tab) => {
  try {
    if (menuItemId === 'selection') await send(await readLinks(tab.id, true), pageUrl)
    // A player often makes its own address, and then the page is what Cosmic can read.
    else if (menuItemId === 'media') await send([{ url: isWeb(srcUrl) ? srcUrl : pageUrl }], pageUrl)
    else await send([{ url: linkUrl ?? pageUrl }], pageUrl)
  } catch (reason) {
    await warn(reason.message)
  }
})

/** There is no window to show a problem in, so the button of the extension does. */
async function warn(message) {
  await chrome.action.setBadgeBackgroundColor({ color: '#d3141f' })
  await chrome.action.setBadgeText({ text: '!' })
  await chrome.action.setTitle({ title: `Cosmic: ${message}` })
  setTimeout(() => {
    void chrome.action.setBadgeText({ text: '' })
    void chrome.action.setTitle({ title: 'Cosmic' })
  }, 8000)
}

/** What the panel of the button asks for. */
const ANSWERS = {
  status: () => tell('status'),
  show: () => tell('show'),
  files: async ({ tabId }) => fileLinks(await readLinks(tabId, false)).length,
  sendFiles: async ({ tabId, page }) => send(fileLinks(await readLinks(tabId, false)), page),
  sendPage: ({ page }) => send([{ url: page }], page),
}

chrome.runtime.onMessage.addListener((message, sender, answer) => {
  const act = ANSWERS[message.type]
  if (!act || sender.id !== chrome.runtime.id) return false
  Promise.resolve(act(message)).then(
    (value) => answer({ value }),
    (reason) => answer({ problem: reason.message }),
  )
  return true
})
