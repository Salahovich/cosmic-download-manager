import { useCallback, useEffect, useState } from 'react'
import { backend } from './backend'
import type { AppState } from './backend/types'
import { type BatchOptions, Composer } from './Composer'
import { type Arrangement, DownloadsPage, PLAIN } from './DownloadsPage'
import { findLinks, hostOf, nameFromLink } from './links'
import { type Section, SettingsPage } from './SettingsPage'
import { Sidebar } from './Sidebar'
import { StatsPage } from './StatsPage'
import { useCopiedLink } from './useCopiedLink'
import { type StagedLink, useStaged } from './useStaged'
import type { Page } from './views'

/** Runs an action and shows its error, if any. Resolves to whether it worked. */
export type Run = (action: () => Promise<unknown>) => Promise<boolean>

const isTyping = (target: EventTarget | null): boolean =>
  target instanceof HTMLElement && target.matches('input:not([type=checkbox]), textarea, select')

const carriesLink = (event: DragEvent): boolean =>
  event.dataTransfer?.types.some((type) => type === 'text/uri-list' || type === 'text/plain') ?? false

export function App() {
  const [state, setState] = useState<AppState>()
  const [page, setPage] = useState<Page>('all')
  const [section, setSection] = useState<Section>('general')
  const [arrangement, setArrangement] = useState<Arrangement>(PLAIN)
  const [added, setAdded] = useState(0)
  const [error, setError] = useState<string>()
  const [dropping, setDropping] = useState(false)
  const { staged, stage, rename, unstage, clear } = useStaged()
  const copied = useCopiedLink(state)

  useEffect(() => {
    void backend.getState().then(setState)
    return backend.onState(setState)
  }, [])

  const theme = state?.settings.theme ?? 'system'
  useEffect(() => {
    document.documentElement.style.colorScheme = theme === 'system' ? 'light dark' : theme
  }, [theme])

  const run = useCallback<Run>(async (action) => {
    setError(undefined)
    try {
      await action()
      return true
    } catch (reason) {
      setError((reason as Error).message)
      return false
    }
  }, [])

  const arrange = useCallback(
    (changes: Partial<Arrangement>) => setArrangement((current) => ({ ...current, ...changes })),
    [],
  )

  useEffect(() => {
    let depth = 0
    // Links can arrive on any page, but the box for them is only on the download pages.
    const receive = (links: string[]): void => {
      stage(links)
      setPage((current) => (current === 'stats' || current === 'settings' ? 'all' : current))
    }
    const enter = (event: DragEvent): void => {
      if (carriesLink(event) && depth++ === 0) setDropping(true)
    }
    const leave = (event: DragEvent): void => {
      if (carriesLink(event) && --depth <= 0) {
        depth = 0
        setDropping(false)
      }
    }
    const over = (event: DragEvent): void => event.preventDefault()
    const drop = (event: DragEvent): void => {
      event.preventDefault()
      depth = 0
      setDropping(false)
      const data = event.dataTransfer
      const links = findLinks(data?.getData('text/uri-list') || data?.getData('text/plain') || '')
      if (links.length) receive(links)
      else setError('There was no web link in what you dropped.')
    }
    const paste = (event: ClipboardEvent): void => {
      if (isTyping(event.target)) return
      const links = findLinks(event.clipboardData?.getData('text') ?? '')
      if (links.length) receive(links)
    }
    const listeners = { dragenter: enter, dragleave: leave, dragover: over, drop, paste }
    for (const [type, listener] of Object.entries(listeners)) {
      window.addEventListener(type, listener as EventListener)
    }
    return () => {
      for (const [type, listener] of Object.entries(listeners)) {
        window.removeEventListener(type, listener as EventListener)
      }
    }
  }, [stage])

  if (!state) return null

  const { downloads, settings } = state

  const openPage = (next: Page): void => {
    setError(undefined)
    setPage(next)
  }

  const download = async (links: StagedLink[], options: BatchOptions): Promise<void> => {
    const batch = links.map(({ url, name }) => ({ url, name: name.trim(), ...options }))
    if (!(await run(() => backend.add(batch)))) return
    clear()
    setArrangement((current) => ({ ...PLAIN, sort: current.sort }))
    if (page !== 'all' && page !== 'unfinished') setPage('all')
    setAdded((count) => count + 1)
  }

  const problem = error && (
    <div className="error" role="alert">
      <span>{error}</span>
      <button className="text-button" onClick={() => setError(undefined)}>
        Dismiss
      </button>
    </div>
  )

  return (
    <div className="app" data-density={settings.density}>
      <Sidebar
        state={state}
        page={page}
        onPage={openPage}
        onLimit={() => {
          setSection('speed')
          openPage('settings')
        }}
      />
      <main className="main">
        {page === 'stats' ? (
          <StatsPage downloads={downloads} />
        ) : page === 'settings' ? (
          <SettingsPage state={state} section={section} onSection={setSection} problem={problem} run={run} />
        ) : (
          <DownloadsPage
            state={state}
            view={page}
            arrangement={arrangement}
            onArrange={arrange}
            added={added}
            run={run}
          >
            {backend.simulated && (
              <p className="preview-note">Preview with sample downloads. Nothing is saved to your disk yet.</p>
            )}
            {problem}
            {copied.link && staged.length === 0 && (
              <div className="offer">
                <p>
                  You copied <strong>{nameFromLink(copied.link)}</strong> from {hostOf(copied.link)}
                </p>
                <button className="button button-quiet" onClick={copied.dismiss}>
                  Ignore
                </button>
                <button
                  className="button"
                  onClick={() => {
                    stage([copied.link!])
                    copied.dismiss()
                  }}
                >
                  Add link
                </button>
              </div>
            )}
            <Composer
              staged={staged}
              downloads={downloads}
              settings={settings}
              dropping={dropping}
              onStage={stage}
              onRename={rename}
              onUnstage={unstage}
              onError={setError}
              onPickFolder={(current) => backend.pickFolder(current)}
              onDownload={download}
            />
          </DownloadsPage>
        )}
      </main>
    </div>
  )
}
