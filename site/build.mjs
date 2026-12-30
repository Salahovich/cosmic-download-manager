// Puts the website together in site/dist: the page, the interface of Cosmic as a demo, and the facts of the
// newest release. Run it from anywhere, after `npm ci` in frontend:
//
//   node site/build.mjs [release.json]
//
// release.json is what `gh release view --json tagName,publishedAt,assets` prints.
import { execFileSync } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const REPOSITORY = 'https://github.com/Salahovich/cosmic-download-manager'
const site = fileURLToPath(new URL('.', import.meta.url))
const root = resolve(site, '..')
const out = join(site, 'dist')

/** What the page says about the download. Without a release, its buttons lead to the list of releases. */
function release(path) {
  const none = { url: `${REPOSITORY}/releases`, about: 'For Windows 10 and 11', sum: '' }
  if (!path || !existsSync(path)) return none
  const { tagName, publishedAt, assets } = JSON.parse(readFileSync(path, 'utf8'))
  const version = /^v(\d+\.\d+\.\d+)$/.exec(tagName)?.[1]
  const installer = assets.find((asset) => asset.name === `Cosmic-${version}-setup.exe`)
  if (!version || !installer) throw new Error(`${tagName} has no installer`)
  const date = new Date(publishedAt).toLocaleDateString('en-GB', { dateStyle: 'long', timeZone: 'UTC' })
  return {
    url: `${REPOSITORY}/releases/download/v${version}/${installer.name}`,
    about: `Version ${version}, ${(installer.size / 1024 ** 2).toFixed(0)} MB, ${date}`,
    sum: /^sha256:([0-9a-f]{64})$/.exec(installer.digest ?? '')?.[1] ?? '',
  }
}

const facts = release(process.argv[2])
rmSync(out, { recursive: true, force: true })
mkdirSync(join(out, 'fonts'), { recursive: true })

const page = readFileSync(join(site, 'index.html'), 'utf8')
  .replaceAll('{{repository}}', REPOSITORY)
  .replaceAll('{{download}}', facts.url)
  .replaceAll('{{about}}', facts.about)
  .replaceAll('{{sum}}', facts.sum)
if (page.includes('{{')) throw new Error('the page has a gap that nothing fills')
writeFileSync(join(out, 'index.html'), page)

for (const folder of ['styles', 'scripts', 'images'])
  cpSync(join(site, folder), join(out, folder), { recursive: true })
cpSync(join(root, 'assets/icon.svg'), join(out, 'images/icon.svg'))
cpSync(join(root, 'docs/cosmic.png'), join(out, 'images/cosmic.png'))
cpSync(join(root, 'store/privacy.html'), join(out, 'privacy.html'))
cpSync(
  join(root, 'frontend/node_modules/@fontsource-variable/dm-sans/files/dm-sans-latin-opsz-normal.woff2'),
  join(out, 'fonts/dm-sans.woff2'),
)

// The interface runs in a browser with made-up downloads. That is the demo.
execFileSync(
  process.execPath,
  [
    join(root, 'frontend/node_modules/vite/bin/vite.js'),
    'build',
    '--base',
    './',
    '--outDir',
    join(out, 'demo'),
    '--logLevel',
    'warn',
  ],
  { cwd: join(root, 'frontend'), stdio: 'inherit' },
)
console.log(`site/dist is ready. ${facts.about}`)
