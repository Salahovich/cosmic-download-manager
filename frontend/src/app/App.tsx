import { useCallback, useEffect, useRef, useState } from 'react'
import { AddDialog } from '../add/AddDialog'
import { useStaged } from '../add/useStaged'
import { backend } from '../backend'
import type { BrowserLink } from '../backend/types'
import { DownloadsPage } from '../downloads/DownloadsPage'
import { LastMinute } from '../downloads/WhenDone'
import { holdKeys } from '../lib/holdKeys'
import { isMagnet, isSameLink, kindOf, nameFromLink } from '../lib/links'
import { SettingsPage } from '../settings/SettingsPage'
import { StatsPage } from '../stats/StatsPage'
import { run } from '../ui/run'
import { SidebarControl } from '../ui/Titlebar'
import { Toast } from '../ui/Toast'
import { UpdateDialog } from '../updates/UpdateDialog'
import { useUpdates } from '../updates/updates'
import { useLanguage } from '../ui/useLanguage'
import { useTheme } from '../ui/useTheme'
import { Hero } from './Hero'
import { Sidebar } from './Sidebar'
import { SpeedCard } from './SpeedCard'
import { useAppState } from './useAppState'
import { useCopiedLink } from './useCopiedLink'
import { useDroppedLinks } from './useDroppedLinks'
import { usePlace } from './usePlace'
import { useReveal } from './useReveal'
import { useSidebar } from './useSidebar'
import { t } from '../lib/lang'

/** The last part of a link only says something when it looks like a file. */
function fileNameOf(link: string): string | undefined {
  const name = nameFromLink(link)
  if (isMagnet(link)) return name
  return kindOf(name) === 'other' ? undefined : name
}

export function App() {
  const place = usePlace()
  const { state, fresh, add } = useAppState(place)
  const revealed = useReveal(place)
  const sidebar = useSidebar(state?.settings.narrowSidebar)
  const update = useUpdates()
  const [updating, setUpdating] = useState(false)
  const copied = useCopiedLink(state)
  useTheme(state?.settings)
  useLanguage(state?.settings.language)

  const [adding, setAdding] = useState(false)
  const links = useStaged(
    (url) => state?.downloads.some((download) => isSameLink(download.url, url)) ?? false,
  )
  const { staged, stage, askAgain, clear } = links
  /** What AI agents have asked in this dialog. */
  const questions = useRef<string[]>([])
  /** Links that came while the dialog was closing. They open it again. */
  const late = useRef<(string | BrowserLink)[]>([])

  // Links that waited for the video tools can be read now.
  const ready = state?.tools.ready
  useEffect(() => {
    if (ready) askAgain()
  }, [ready, askAgain])

  const receive = useCallback(
    (links: (string | BrowserLink)[]) => {
      if (document.querySelector('.add[data-closing]')) {
        late.current.push(...links)
        return
      }
      questions.current.push(
        ...links.flatMap((link) => (typeof link !== 'string' && link.asked ? [link.asked.question] : [])),
      )
      stage(links)
      setAdding(true)
    },
    [stage],
  )
  const dropping = useDroppedLinks(receive)

  // The dialog cannot be on top of another one that waits for an answer.
  const here = state !== undefined
  useEffect(() => {
    if (!here) return
    return backend.onLinks((links) => {
      const other = document.querySelector<HTMLDialogElement>('dialog:not(.add):not([data-closing])')
      other?.dispatchEvent(new Event('cancel', { cancelable: true }))
      holdKeys()
      receive(links)
    })
  }, [here, receive])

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

  if (!state) return null

  const { downloads, settings } = state
  const { page } = place

  const closeDialog = (): void => {
    setAdding(false)
    clear()
    const asked = questions.current.splice(0)
    if (asked.length) void backend.declined(asked)
    const links = late.current.splice(0)
    // Later, because a new dialog has to be made for them.
    if (links.length) setTimeout(() => receive(links))
  }

  return (
    <SidebarControl value={sidebar}>
      <div className="app" data-density={settings.density} data-narrow={sidebar.narrow || undefined}>
        <Sidebar
          downloads={downloads}
          page={page}
          onPage={place.setPage}
          speedMode={settings.speedMode}
          slowSpeed={settings.slowSpeed}
          moderateSpeed={settings.moderateSpeed}
          onSpeedMode={(speedMode) => void run(() => backend.updateSettings({ speedMode }))}
          update={update?.ready ? update.version : undefined}
          onUpdate={() => setUpdating(true)}
        />
        <main className="main">
          {page === 'stats' ? (
            <StatsPage downloads={downloads} />
          ) : page === 'settings' ? (
            <SettingsPage state={state} section={place.section} onSection={place.setSection} />
          ) : (
            <DownloadsPage
              state={state}
              view={page}
              arrangement={place.arrangement}
              onArrange={place.arrange}
              fresh={fresh}
              revealed={revealed}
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
                    mode={settings.speedMode}
                    limit={settings.speedLimit}
                    onLimit={() => {
                      place.setSection('speed')
                      place.setPage('settings')
                    }}
                    onHide={() => void run(() => backend.updateSettings({ showSpeed: false }))}
                  />
                )}
              </div>
              {backend.simulated && (
                <p className="preview-note">
                  {t('Preview with sample downloads. Nothing is saved to your disk yet.')}
                </p>
              )}
            </DownloadsPage>
          )}
        </main>
        <Toast />
        {updating && update && <UpdateDialog status={update} onClose={() => setUpdating(false)} />}
        {state.whenDone.at !== undefined && <LastMinute whenDone={state.whenDone} />}
        {adding && (
          <AddDialog
            staged={staged}
            notice={links.notice}
            downloads={downloads}
            settings={settings}
            tools={state.tools}
            onInstallTools={() => void run(() => backend.installTools())}
            onKnowTorrents={() => void run(() => backend.updateSettings({ knowsTorrents: true }))}
            onStage={stage}
            onChange={links.change}
            onUnstage={links.unstage}
            onOpen={links.askQualities}
            onLookInside={links.lookInside}
            onSwapTorrent={links.swap}
            onTakeFiles={links.take}
            onPickFolder={(current) => backend.pickFolder(current)}
            onDownload={add}
            onClose={closeDialog}
          />
        )}
      </div>
    </SidebarControl>
  )
}
