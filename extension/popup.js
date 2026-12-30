import { DEFAULTS, hostOf, isIgnored, isWeb } from './rules.js'

const MB = 1024 * 1024
const SIZES = [
  [0, 'Any'],
  [MB, '1 MB'],
  [10 * MB, '10 MB'],
  [100 * MB, '100 MB'],
]
const $ = (id) => document.getElementById(id)

async function ask(type, more) {
  const { value, problem } = await chrome.runtime.sendMessage({ type, ...more })
  if (problem) throw new Error(problem)
  return value
}

/** Runs what a button does, and closes the panel when it worked. */
async function act(button, action) {
  button.disabled = true
  $('problem').hidden = true
  try {
    await action()
    close()
  } catch (reason) {
    $('problem').textContent = reason.message
    $('problem').hidden = false
    button.disabled = false
  }
}

const [tab] = await chrome.tabs.query({ active: true, currentWindow: true })
const page = tab?.url ?? ''
const host = hostOf(page)
const web = isWeb(page)
const settings = await chrome.storage.local.get(DEFAULTS)
const save = (changes) => chrome.storage.local.set(Object.assign(settings, changes))

const paint = () => {
  $('catching').checked = settings.catching
  const on = settings.catching || settings.button
  $('button').checked = settings.button
  $('here').checked = on && !isIgnored(host, settings.ignored)
  $('here').disabled = !on
}
$('siteRow').hidden = !web
$('site').textContent = host
for (const [size, name] of SIZES) {
  const label = document.createElement('label')
  const input = Object.assign(document.createElement('input'), {
    type: 'radio',
    name: 'size',
    checked: size === settings.smallest,
    onchange: () => save({ smallest: size }),
  })
  label.append(input, name)
  $('sizes').append(label)
}
paint()

$('catching').onchange = async ({ target }) => {
  await save({ catching: target.checked })
  paint()
}
$('button').onchange = async ({ target }) => {
  await save({ button: target.checked })
  paint()
}
$('here').onchange = async ({ target }) => {
  const others = settings.ignored.filter((site) => host !== site && !host.endsWith(`.${site}`))
  await save({ ignored: target.checked ? others : [...others, host] })
  paint()
}
$('page').disabled = !web
$('page').onclick = ({ currentTarget }) => act(currentTarget, () => ask('sendPage', { page }))
if (web) {
  ask('hasVideo', { tabId: tab.id }).then(
    (playing) => {
      if (!playing) return
      $('pageTitle').textContent = 'Download the video'
      $('pageAbout').textContent = 'The one that is open on this page'
      $('page').onclick = ({ currentTarget }) =>
        act(currentTarget, () => ask('sendPlaying', { tabId: tab.id }))
    },
    () => {},
  )
}
$('files').disabled = true
$('files').onclick = ({ currentTarget }) =>
  act(currentTarget, () => ask('sendFiles', { tabId: tab.id, page }))
$('open').onclick = ({ currentTarget }) => act(currentTarget, () => ask('show'))

const showFiles = (count) => {
  $('count').textContent = count
    ? `${count} ${count === 1 ? 'link' : 'links'} to choose from`
    : 'No links to files here'
  $('files').disabled = !count
}
if (web) ask('files', { tabId: tab.id }).then(showFiles, () => showFiles(0))
else showFiles(0)

ask('status').then(
  ({ running }) => {
    $('status').textContent = running ? 'Connected' : 'Not running'
    $('status').toggleAttribute('data-on', running)
  },
  () => {
    $('status').textContent = 'Not connected'
    $('setup').hidden = false
    $('actions').hidden = true
    $('open').disabled = true
  },
)
