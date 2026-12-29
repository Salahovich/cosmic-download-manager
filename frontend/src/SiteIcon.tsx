import icons from './siteIcons.json'
import { siteOf } from './sites'

const ICONS = icons as Record<string, { svg: string; plain?: boolean }>

const cache = new Map<string, string>()
function urlOf(id: string): string {
  let url = cache.get(id)
  if (!url) cache.set(id, (url = `url("data:image/svg+xml,${encodeURIComponent(ICONS[id]!.svg)}")`))
  return url
}

/** The logo of the website a link belongs to, or its first letter when there is no logo for it. */
export function SiteIcon({ url, size = 20 }: { url: string; size?: number }) {
  const { id, name } = siteOf(url)
  const box = { width: size, height: size }
  if (!id) {
    return (
      <span className="site-letter" style={{ ...box, fontSize: size * 0.55 }} title={name} aria-hidden>
        {letterOf(name)}
      </span>
    )
  }
  const image = urlOf(id)
  return (
    <span
      className="site-icon"
      title={name}
      aria-hidden
      style={
        ICONS[id]!.plain
          ? { ...box, background: 'var(--text)', mask: `${image} center / contain no-repeat` }
          : { ...box, background: `${image} center / contain no-repeat` }
      }
    />
  )
}

/** The letter of the part people know: "e" for media.example.edu, not "m". */
const letterOf = (host: string): string => (host.split('.').at(-2) ?? host).charAt(0).toUpperCase()
