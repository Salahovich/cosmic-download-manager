import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import { backend } from './backend'
import type { AppState, NewDownload } from './backend/types'
import { AddDialog } from './AddDialog'
import { Problem } from './Dialog'
import { type Arrangement, DownloadsPage, PLAIN } from './DownloadsPage'
import { Hero } from './Hero'
import { findLinks, kindOf, nameFromLink } from './links'
import { type Section, SettingsPage } from './SettingsPage'
import { Sidebar } from './Sidebar'
import { SpeedCard } from './SpeedCard'
import { StatsPage } from './StatsPage'
import { useCopiedLink } from './useCopiedLink'
import { useStaged } from './useStaged'
import { SidebarControl } from './Titlebar'
import { Toast } from './Toast'
import type { Page } from './views'

/** Runs an action and shows its error, if any. Resolves to whether it worked. */
export type Run = (action: () => Promise<unknown>) => Promise<boolean>

const isTyping = (target: EventTarget | null): boolean =>
  target instanceof HTMLElement && target.matches('input:not([type=checkbox]), textarea, select')

const carriesLink = (event: DragEvent): boolean =>
  event.dataTransfer?.types.some((type) => type === 'text/uri-list' || type === 'text/plain') ?? false

/** The last part of a link only says something when it looks like a file. */
function fileNameOf(link: string): string | undefined {
  const name = nameFromLink(link)
  return kindOf(name) === 'other' ? undefined : name
}

const NOTHING: string[] = []

export function App() {
  const [state, setState] = useState<AppState>()
  const [page, setPage] = useState<Page>('all')
  const [section, setSection] = useState<Section>('general')
  const [arrangement, setArrangement] = useState<Arrangement>(PLAIN)
  const [adding, setAdding] = useState(false)
  /** The downloads that were just added, for their entrance. */
  const [fresh, setFresh] = useState(NOTHING)
  /** Links that came while the dialog was closing. They open it again. */
  const late = useRef<string[]>([])
  const [error, setError] = useState<string>()
  const [dropping, setDropping] = useState(false)
  const links = useStaged((url) => state?.downloads.some((download) => download.url === url) ?? false)
  const { staged, stage, askAgain, clear } = links
  const copied = useCopiedLink(state)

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

  const theme = state?.settings.theme ?? 'system'
  useEffect(() => {
    document.documentElement.style.colorScheme = theme === 'system' ? 'light dark' : theme
  }, [theme])

  // Links that waited for the video tools can be read now.
  const ready = state?.tools.ready
  useEffect(() => {
    if (ready) askAgain()
  }, [ready, askAgain])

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

  const receive = useCallback(
    (links: string[]) => {
      if (document.querySelector('.add[data-closing]')) {
        late.current.push(...links)
        return
      }
      setError(undefined)
      stage(links)
      setAdding(true)
    },
    [stage],
  )

  const narrow = state?.settings.narrowSidebar ?? false
  const sidebar = useMemo(
    () => ({ narrow, toggle: () => void run(() => backend.updateSettings({ narrowSidebar: !narrow })) }),
    [narrow, run],
  )

  useEffect(() => {
    const keyDown = (event: KeyboardEvent): void => {
      const key = event.key.toLowerCase()
      if (!(event.ctrlKey || event.metaKey) || (key !== 'n' && key !== 'b')) return
      event.preventDefault()
      if (document.querySelector('dialog:not([data-closing])')) return
      if (key === 'n') setAdding(true)
      else sidebar.toggle()
    }
    window.addEventListener('keydown', keyDown)
    return () => window.removeEventListener('keydown', keyDown)
  }, [sidebar])

  useEffect(() => {
    let depth = 0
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
  }, [receive])

  if (!state) return null

  const { downloads, settings } = state

  const openPage = (next: Page): void => {
    setError(undefined)
    setPage(next)
  }

  const closeDialog = (): void => {
    setAdding(false)
    setError(undefined)
    clear()
    const links = late.current.splice(0)
    // Later, because a new dialog has to be made for them.
    if (links.length) setTimeout(() => receive(links))
  }

  /** Adds the downloads, shows them, and returns the icons of the first ones. */
  const download = async (batch: NewDownload[], group?: string): Promise<HTMLElement[] | undefined> => {
    const before = new Set(downloads.map(({ id }) => id))
    const closed = settings.closedSections.split(' ').filter((name) => name !== 'unfinished')
    if (settings.closedSections.includes('unfinished')) {
      await run(() => backend.updateSettings({ closedSections: closed.join(' ') }))
    }
    known.current = before
    const worked = await run(() => backend.add(batch, group))
    known.current = undefined
    if (!worked) return undefined
    const { downloads: now } = await backend.getState()
    const added = now.filter(({ id }) => !before.has(id)).map(({ id }) => id)
    flushSync(() => {
      setArrangement((current) => ({ ...PLAIN, sort: current.sort }))
      setPage((current) => (current === 'unfinished' ? current : 'all'))
      setFresh((current) => (current.join() === added.join() ? current : added))
    })
    setTimeout(() => setFresh((current) => (current.join() === added.join() ? NOTHING : current)), 1200)
    return added
      .slice(0, 5)
      .map((id) => document.querySelector<HTMLElement>(`[data-id="${id}"] [data-icon]`))
      .filter((icon) => icon !== null)
  }

  const problem = error && (
    <div className="error" role="alert">
      <span>{error}</span>
      <button type="button" className="text-button" onClick={() => setError(undefined)}>
        Dismiss
      </button>
    </div>
  )

  return (
    <Problem value={problem}>
      <SidebarControl value={sidebar}>
        <div className="app" data-density={settings.density} data-narrow={narrow || undefined}>
          <Sidebar downloads={downloads} page={page} onPage={openPage} />
          <main className="main">
            {page === 'stats' ? (
              <StatsPage downloads={downloads} />
            ) : page === 'settings' ? (
              <SettingsPage
                state={state}
                section={section}
                onSection={setSection}
                problem={problem}
                run={run}
              />
            ) : (
              <DownloadsPage
                state={state}
                view={page}
                arrangement={arrangement}
                onArrange={arrange}
                fresh={fresh}
                run={run}
              >
                <div className="top-cards">
                  <Hero
                    large={downloads.length === 0}
                    dropping={dropping}
                    copied={copied.link ? { link: copied.link, name: fileNameOf(copied.link) } : undefined}
                    onAdd={() => setAdding(true)}
                    onTake={() => {
                      receive([copied.link!])
                      copied.dismiss()
                    }}
                    onIgnore={copied.dismiss}
                  />
                  {settings.showSpeed && downloads.length > 0 && (
                    <SpeedCard
                      speed={downloads.reduce((total, { speed }) => total + speed, 0)}
                      limit={settings.speedLimit}
                      onLimit={() => {
                        setSection('speed')
                        openPage('settings')
                      }}
                      onHide={() => void run(() => backend.updateSettings({ showSpeed: false }))}
                    />
                  )}
                </div>
                {backend.simulated && (
                  <p className="preview-note">
                    Preview with sample downloads. Nothing is saved to your disk yet.
                  </p>
                )}
                {problem}
              </DownloadsPage>
            )}
          </main>
          <Toast />
          {adding && (
            <AddDialog
              staged={staged}
              notice={links.notice}
              downloads={downloads}
              settings={settings}
              tools={state.tools}
              onInstallTools={() => void run(() => backend.installTools())}
              onStage={stage}
              onChange={links.change}
              onUnstage={links.unstage}
              onOpen={links.askQualities}
              onPickFolder={(current) => backend.pickFolder(current)}
              onDownload={download}
              onClose={closeDialog}
            />
          )}
        </div>
      </SidebarControl>
    </Problem>
  )
}
