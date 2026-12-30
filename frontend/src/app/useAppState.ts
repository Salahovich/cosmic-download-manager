import { useEffect, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import { backend } from '../backend'
import type { AppState, NewDownload } from '../backend/types'
import { run } from '../ui/run'
import type { Place } from './usePlace'

const NOTHING: string[] = []
/** How long the entrance of new downloads takes. In milliseconds. */
const ENTRANCE = 1200

/** Everything the engine knows, always up to date, and the way to add downloads to it. */
export function useAppState({ showAll }: Place) {
  const [state, setState] = useState<AppState>()
  /** The downloads that were just added, for their entrance. */
  const [fresh, setFresh] = useState(NOTHING)
  /** What was there before downloads were added, so that new ones are known when they come. */
  const known = useRef<Set<string>>(undefined)

  useEffect(() => {
    void backend.getState().then(setState)
    return backend.onState((next) => {
      const added = known.current && next.downloads.filter(({ id }) => !known.current!.has(id))
      if (added?.length) {
        known.current = undefined
        setFresh(added.map(({ id }) => id))
      }
      setState(next)
    })
  }, [])

  /** Adds the downloads, shows them, and returns the icons of the first ones. */
  const add = async (batch: NewDownload[], group?: string): Promise<HTMLElement[] | undefined> => {
    if (!state) return undefined
    const before = new Set(state.downloads.map(({ id }) => id))
    const closed = state.settings.closedSections.split(' ')
    if (closed.includes('unfinished')) {
      const closedSections = closed.filter((name) => name !== 'unfinished').join(' ')
      await run(() => backend.updateSettings({ closedSections }))
    }
    known.current = before
    const worked = await run(() => backend.add(batch, group))
    known.current = undefined
    if (!worked) return undefined
    const { downloads } = await backend.getState()
    const added = downloads.filter(({ id }) => !before.has(id)).map(({ id }) => id)
    flushSync(() => {
      showAll('unfinished')
      setFresh((current) => (current.join() === added.join() ? current : added))
    })
    setTimeout(() => setFresh((current) => (current.join() === added.join() ? NOTHING : current)), ENTRANCE)
    return added
      .slice(0, 5)
      .map((id) => document.querySelector<HTMLElement>(`[data-id="${id}"] [data-icon]`))
      .filter((icon) => icon !== null)
  }

  return { state, fresh, add }
}
