import { hostOf, isMagnet } from './links'
import { many, plain } from './lang'

export interface Site {
  /** Also the name of its icon in siteIcons.json. Undefined for sites without one. */
  id?: string
  name: string
}

// Each line: id, name, then the hosts, with the servers a site keeps its files on.
// Icons come from scripts/site-icons.mjs; run `npm run site-icons` after adding a line.
const TABLE = `
youtube | YouTube | youtube.com youtu.be googlevideo.com ytimg.com
facebook | Facebook | facebook.com fb.watch fb.com fbcdn.net
x | X | x.com twitter.com t.co twimg.com
instagram | Instagram | instagram.com cdninstagram.com
tiktok | TikTok | tiktok.com tiktokcdn.com
whatsapp | WhatsApp | whatsapp.com whatsapp.net
telegram | Telegram | telegram.org t.me telegram.me
reddit | Reddit | reddit.com redd.it redditmedia.com
linkedin | LinkedIn | linkedin.com licdn.com
pinterest | Pinterest | pinterest.com pin.it pinimg.com
snapchat | Snapchat | snapchat.com
threads | Threads | threads.net threads.com
bluesky | Bluesky | bsky.app bsky.social
mastodon | Mastodon | mastodon.social
tumblr | Tumblr | tumblr.com
discord | Discord | discord.com discordapp.com discordapp.net
vk | VK | vk.com vkvideo.ru
twitch | Twitch | twitch.tv ttvnw.net
kick | Kick | kick.com
vimeo | Vimeo | vimeo.com vimeocdn.com
dailymotion | Dailymotion | dailymotion.com dai.ly
rumble | Rumble | rumble.com
bilibili | Bilibili | bilibili.com b23.tv bilivideo.com
spotify | Spotify | spotify.com scdn.co
soundcloud | SoundCloud | soundcloud.com sndcdn.com
bandcamp | Bandcamp | bandcamp.com bcbits.com
github | GitHub | github.com githubusercontent.com github.io ghcr.io
gitlab | GitLab | gitlab.com
bitbucket | Bitbucket | bitbucket.org
sourceforge | SourceForge | sourceforge.net
stackoverflow | Stack Overflow | stackoverflow.com
npm | npm | npmjs.com npmjs.org
python | Python | python.org pypi.org pythonhosted.org
nodejs | Node.js | nodejs.org
docker | Docker | docker.com docker.io
rust | Rust | rust-lang.org crates.io
go | Go | go.dev golang.org
huggingface | Hugging Face | huggingface.co hf.co
kaggle | Kaggle | kaggle.com
googledrive | Google Drive | drive.google.com drive.usercontent.google.com docs.google.com
googleplay | Google Play | play.google.com
google | Google | google.com googleapis.com googleusercontent.com gstatic.com dl.google.com
dropbox | Dropbox | dropbox.com dropboxusercontent.com db.tt
mega | MEGA | mega.nz mega.io mega.co.nz
mediafire | MediaFire | mediafire.com
wetransfer | WeTransfer | wetransfer.com we.tl
box | Box | box.com boxcdn.net
onedrive | OneDrive | onedrive.live.com 1drv.ms onedrive.com sharepoint.com
microsoft | Microsoft | microsoft.com windows.com live.com windowsupdate.com
apple | Apple | apple.com icloud.com mzstatic.com cdn-apple.com
aws | Amazon Web Services | amazonaws.com cloudfront.net aws.amazon.com
cloudflare | Cloudflare | cloudflare.com r2.dev
adobe | Adobe | adobe.com
nvidia | NVIDIA | nvidia.com
jetbrains | JetBrains | jetbrains.com
figma | Figma | figma.com
notion | Notion | notion.so notion.site
slack | Slack | slack.com slack-edge.com
zoom | Zoom | zoom.us zoom.com
steam | Steam | steampowered.com steamcommunity.com steamcontent.com steamstatic.com
epicgames | Epic Games | epicgames.com
itchdotio | itch.io | itch.io itch.zone
curseforge | CurseForge | curseforge.com forgecdn.net
modrinth | Modrinth | modrinth.com
ubuntu | Ubuntu | ubuntu.com
debian | Debian | debian.org
fedora | Fedora | fedoraproject.org
archlinux | Arch Linux | archlinux.org
linuxmint | Linux Mint | linuxmint.com
blender | Blender | blender.org
mozilla | Mozilla | mozilla.org mozilla.net
fdroid | F-Droid | f-droid.org
obsstudio | OBS Studio | obsproject.com
internetarchive | Internet Archive | archive.org
wikipedia | Wikipedia | wikipedia.org wikimedia.org
medium | Medium | medium.com
patreon | Patreon | patreon.com patreonusercontent.com
udemy | Udemy | udemy.com udemycdn.com
coursera | Coursera | coursera.org
khanacademy | Khan Academy | khanacademy.org
scribd | Scribd | scribd.com
flickr | Flickr | flickr.com staticflickr.com
imgur | Imgur | imgur.com
giphy | GIPHY | giphy.com
unsplash | Unsplash | unsplash.com
pexels | Pexels | pexels.com
pixabay | Pixabay | pixabay.com
`

const BY_HOST = new Map<string, Site>()
export const SITES: Required<Site>[] = TABLE.trim()
  .split('\n')
  .map((line) => {
    const [id, name, hosts] = line.split('|').map((cell) => cell.trim()) as [string, string, string]
    const site = { id, name }
    for (const host of hosts.split(' ')) BY_HOST.set(host, site)
    return site
  })

/** Finds the website behind a link. The closest host wins, so Drive is not taken for Google. */
export function siteOf(url: string): Site {
  if (isMagnet(url)) return { name: 'Torrent' }
  const host = hostOf(url).replace(/:\d+$/, '')
  const labels = host.split('.')
  for (let from = 0; from < labels.length - 1; from++) {
    const site = BY_HOST.get(labels.slice(from).join('.'))
    if (site) return site
  }
  return { name: host }
}

/** A name for a group: the list the links come from, or else their website. */
export function suggestGroup(links: { url: string; list?: string }[]): string {
  const same = (values: (string | undefined)[]): string | undefined =>
    new Set(values).size === 1 ? values[0] : undefined
  return (
    same(links.map(({ list }) => list)) ??
    same(links.map(({ url }) => siteOf(url).name)) ??
    plain(many(links.length, '{0} download', '{0} downloads'))
  )
}
