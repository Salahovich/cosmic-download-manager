// Writes src/icons/siteIcons.json: one icon for each website in src/lib/sites.ts.
// Colour logos come from gilbarbara/logos, the rest from simple-icons. Both are CC0;
// the logos stay trademarks of their owners.
import { readFileSync, writeFileSync } from 'node:fs'
import * as simple from 'simple-icons'

const logos = JSON.parse(readFileSync('node_modules/@iconify-json/logos/icons.json', 'utf8'))
const ids = [...readFileSync('src/lib/sites.ts', 'utf8').matchAll(/^(\w+) \| /gm)].map((match) => match[1])

// Colour logos that read well at 22 pixels on light and on dark.
const COLOUR = {
  youtube: 'youtube-icon', facebook: 'facebook', whatsapp: 'whatsapp-icon',
  telegram: 'telegram', reddit: 'reddit-icon', linkedin: 'linkedin-icon', pinterest: 'pinterest',
  bluesky: 'bluesky', mastodon: 'mastodon-icon', discord: 'discord-icon', vimeo: 'vimeo-icon',
  spotify: 'spotify-icon', gitlab: 'gitlab-icon', bitbucket: 'bitbucket', stackoverflow: 'stackoverflow-icon',
  npm: 'npm-icon', python: 'python', nodejs: 'nodejs-icon', docker: 'docker-icon', googledrive: 'google-drive',
  googleplay: 'google-play-icon', google: 'google-icon', dropbox: 'dropbox', microsoft: 'microsoft-icon',
  cloudflare: 'cloudflare-icon', figma: 'figma', slack: 'slack-icon', jetbrains: 'jetbrains-icon',
  blender: 'blender', adobe: 'adobe-icon', flickr: 'flickr-icon', zoom: 'zoom-icon',
  onedrive: 'microsoft-onedrive', scribd: 'scribd-icon', aws: 'aws',
}
// Too dark or too grey for one of the themes, so these take the colour of the text too.
const PLAIN = new Set(['aws', 'internetarchive'])

const bySlug = new Map(Object.values(simple).map((icon) => [icon.slug, icon]))
const luminance = (hex) => {
  const [r, g, b] = [0, 2, 4].map((at) => {
    const value = parseInt(hex.slice(at, at + 2), 16) / 255
    return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

const icons = {}
const missing = []
for (const id of ids) {
  const logo = COLOUR[id]
  if (logo && logos.icons[logo]) {
    const { body, width = logos.width ?? 256, height = logos.height ?? 256 } = logos.icons[logo]
    const side = Math.max(width, height)
    const box = [(width - side) / 2, (height - side) / 2, side, side].join(' ')
    icons[id] = {
      svg: `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" viewBox="${box}">${body}</svg>`,
      ...(PLAIN.has(id) && { plain: true }),
    }
    continue
  }
  const icon = bySlug.get(id)
  if (!icon) {
    missing.push(id)
    continue
  }
  // Black and near-white logos take the colour of the text, so they show in both themes.
  const light = luminance(icon.hex)
  const plain = PLAIN.has(id) || light < 0.06 || light > 0.75
  icons[id] = {
    svg: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="#${plain ? '000' : icon.hex}"><path d="${icon.path}"/></svg>`,
    ...(plain && { plain: true }),
  }
}
writeFileSync('src/icons/siteIcons.json', `${JSON.stringify(icons, null, 1)}\n`)
const sizes = Object.entries(icons).map(([id, { svg }]) => [svg.length, id]).sort((a, b) => b[0] - a[0])
console.log(`${ids.length} websites, ${sizes.length} icons, ${Math.round(sizes.reduce((sum, [size]) => sum + size, 0) / 1024)} KB`)
console.log('largest', sizes.slice(0, 6).map(([size, id]) => `${id} ${(size / 1024).toFixed(1)}`).join(', '))
if (missing.length) console.log('without icon', missing.join(', '))
