import { LoaderCircle, Square } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { backend } from '../backend'
import type { Depth, Finding, Kind, SiteFiles as Found } from '../backend/types'
import { KindIcon } from '../icons/KindIcon'
import { Select } from '../ui/Select'
import { KINDS, VIEW_NAMES } from '../lib/views'

const DEPTHS: { value: Depth; name: string; short: string }[] = [
  { value: 'page', name: 'This page', short: 'This page' },
  { value: 'linked', name: 'Pages it links to', short: 'Pages it links to' },
  { value: 'site', name: 'Whole website', short: 'Whole website' },
]

export interface SiteSearch {
  url: string
  depth: Depth
  /** Undefined until the first answer. */
  found?: Found
  problem?: string
  /** How far it is, while it runs. */
  progress?: Finding
  /** The kinds the person does not want. */
  without: Kind[]
}

const count = (number: number, name: string): string =>
  `${number.toLocaleString('en')} ${name}${number === 1 ? '' : 's'}`

export const wantedOf = ({ found, without }: SiteSearch): Found['files'] =>
  found?.files.filter(({ kind }) => !without.includes(kind)) ?? []

/** Looks for the files of a website, one search at a time. */
export function useSiteSearch() {
  const [search, setSearch] = useState<SiteSearch>()
  const running = useRef<object>(undefined)

  const stop = useCallback(() => {
    if (!running.current) return
    running.current = undefined
    void backend.stopFinding()
  }, [])
  useEffect(() => stop, [stop])
  useEffect(
    () =>
      backend.onFinding((progress) => {
        if (running.current) setSearch((old) => old?.progress && { ...old, progress })
      }),
    [],
  )

  const start = useCallback((url: string, depth: Depth) => {
    const mine = {}
    running.current = mine
    setSearch((old) => ({
      without: old?.without ?? [],
      url,
      depth,
      progress: { pages: 0, files: 0 },
    }))
    const end = (changes: Partial<SiteSearch>): void => {
      // Another search has begun, or nobody wants to know any more.
      if (running.current !== mine) return
      running.current = undefined
      setSearch((old) => old && { ...old, ...changes, progress: undefined })
    }
    backend.findFiles(url, depth).then(
      (found) => end({ found }),
      (reason: Error) => end({ problem: reason.message }),
    )
  }, [])

  const leave = useCallback(() => {
    stop()
    setSearch(undefined)
  }, [stop])

  const without = (kinds: Kind[]): void => setSearch((old) => old && { ...old, without: kinds })
  return { search, start, leave, without }
}

interface Props {
  search: SiteSearch
  onDepth: (depth: Depth) => void
  onWithout: (kinds: Kind[]) => void
}

/** What was found on a website, and how far to look. */
export function SiteFiles({ search, onDepth, onWithout }: Props) {
  const { found, problem, progress, depth, without } = search
  const kinds = KINDS.map((kind) => ({
    kind,
    files: found?.files.filter((file) => file.kind === kind).length ?? 0,
  })).filter(({ files }) => files > 0)

  return (
    <div className="site-files">
      <div className="site-search">
        <Select label="Where to look" value={depth} choices={DEPTHS} onChange={onDepth} />
        <p role="status">
          {progress ? (
            <>
              <LoaderCircle size={14} className="spin" aria-hidden />
              {progress.pages === 0
                ? 'Reading the page'
                : `${count(progress.pages, 'page')} read, ${count(progress.files, 'file')} found`}
            </>
          ) : (
            kinds.length > 0 && `${count(found!.files.length, 'file')} on ${count(found!.pages, 'page')}`
          )}
        </p>
        {progress && depth !== 'page' && (
          <button type="button" className="button" onClick={() => void backend.stopFinding()}>
            <Square size={11} fill="currentColor" aria-hidden /> Stop
          </button>
        )}
      </div>
      {problem && <p className="field-error">{problem}</p>}
      {found && (
        <>
          {kinds.length > 0 ? (
            <div className="site-kinds" role="group" aria-label="Kinds of files">
              {kinds.map(({ kind, files }) => (
                <button
                  key={kind}
                  type="button"
                  aria-pressed={!without.includes(kind)}
                  onClick={() =>
                    onWithout(
                      without.includes(kind) ? without.filter((one) => one !== kind) : [...without, kind],
                    )
                  }
                >
                  <KindIcon kind={kind} size={15} /> {VIEW_NAMES[kind]}
                  <span>{files.toLocaleString('en')}</span>
                </button>
              ))}
            </div>
          ) : (
            <p className="note">
              {depth === 'page'
                ? 'There are no files on this page. Maybe the pages it links to have some.'
                : 'There are no files on these pages. Cosmic cannot see what a page only loads later.'}
            </p>
          )}
          {found.more && (
            <p className="note">This website has more than Cosmic looks at. These are the first files.</p>
          )}
          {found.private > 0 && (
            <p className="note">
              {found.private === 1
                ? 'The website asks programs not to read one of its pages, so Cosmic left it out.'
                : `The website asks programs not to read ${count(found.private, 'page')}, so Cosmic left them out.`}
            </p>
          )}
        </>
      )}
    </div>
  )
}
