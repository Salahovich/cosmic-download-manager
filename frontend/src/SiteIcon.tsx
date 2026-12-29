import { useEffect, useReducer } from 'react'
import { backend } from './backend'
import { hostOf } from './links'
import icons from './siteIcons.json'
import { siteOf } from './sites'

const ICONS = icons as Record<string, { svg: string; plain?: boolean }>

const cache = new Map<string, string>()
function urlOf(id: string): string {
  let url = cache.get(id)
  if (!url) cache.set(id, (url = `url("data:image/svg+xml,${encodeURIComponent(ICONS[id]!.svg)}")`))
  return url
}

/** The icons that websites have themselves, by host. Empty for those without one. */
const own = new Map<string, string>()
const asked = new Map<string, Promise<void>>()

function askFor(host: string, url: string): Promise<void> {
  let answer = asked.get(host)
  if (!answer) {
    answer = backend.siteIcon(url, true).then(
      (icon) => void own.set(host, icon),
      () => void own.set(host, ''),
    )
    asked.set(host, answer)
  }
  return answer
}

/** The icon of a website that is not one of the well-known ones, once it is there. */
function useOwnIcon(url: string, wanted: boolean, quiet: boolean): string | undefined {
  const [, refresh] = useReducer((count: number) => count + 1, 0)
  const host = hostOf(url)
  useEffect(() => {
    if (!wanted || own.has(host)) return
    let current = true
    const loaded = quiet
      ? backend.siteIcon(url, false).then((icon) => void (icon && own.set(host, icon)))
      : askFor(host, url)
    loaded.then(
      () => current && refresh(),
      () => {},
    )
    return () => void (current = false)
  }, [url, host, wanted, quiet])
  return own.get(host)
}

interface Props {
  url: string
  size?: number
  /** For a link nobody chose yet: its website must not hear about it. */
  quiet?: boolean
}

/** The logo of the website a link belongs to, or its first letter when there is no logo for it. */
export function SiteIcon({ url, size = 20, quiet = false }: Props) {
  const { id, name } = siteOf(url)
  const icon = useOwnIcon(url, !id, quiet)
  const [, refresh] = useReducer((count: number) => count + 1, 0)
  const box = { width: size, height: size }
  if (icon) {
    return (
      <img
        className="site-own"
        src={icon}
        alt=""
        title={name}
        draggable={false}
        style={box}
        onError={() => {
          own.set(hostOf(url), '')
          refresh()
        }}
      />
    )
  }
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
