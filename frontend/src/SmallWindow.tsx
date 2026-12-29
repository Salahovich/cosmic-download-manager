import { Window } from '@wailsio/runtime'
import { Check, ExternalLink, FolderOpen, Pause, Play, RotateCw, Trash2 } from 'lucide-react'
import { type ReactNode, useCallback, useEffect, useRef, useState } from 'react'
import { AddForm } from './AddForm'
import { backend } from './backend'
import type { BrowserLink, Download, SmallState, ToolsStatus } from './backend/types'
import { drawsWindowButtons, inDesktop } from './desktop'
import { FileIcon } from './FileIcon'
import { averageOf, formatAmount, formatDuration, formatSpeed, progressOf, timeLeftOf } from './format'
import { holdKeys } from './holdKeys'
import { Logo } from './Logo'
import { Bar } from './Progress'
import { StateLabel, stateOf } from './Row'
import { SiteIcon } from './SiteIcon'
import { siteOf } from './sites'
import type { StagedLink } from './staged'
import { Strip } from './Strip'
import { complain, Toast } from './Toast'
import { useStaged } from './useStaged'
import { formatSoon, isSnoozed } from './waiting'
import { WindowButtons } from './WindowButtons'

/** The same as in internal/app/small.go. */
const [WIDTH, HEIGHT, TALL] = [640, 250, 610]

const close = (): void => void (inDesktop && Window.Close())

/** Runs an action and shows its error, if any. Resolves to whether it worked. */
const run = async (action: () => Promise<unknown>): Promise<boolean> => {
  try {
    await action()
    return true
  } catch (reason) {
    complain((reason as Error).message)
    return false
  }
}

/**
 * The window of one download that came from a browser. It asks, shows the
 * progress, and says when the file is there, always in the same place and size.
 */
export function SmallWindow({ id }: { id: string }) {
  const [state, setState] = useState<SmallState>()
  const download = state?.download

  const load = useCallback(() => backend.small(id).then(setState), [id])
  useEffect(() => {
    const stop = backend.onSmall(id, (download) => setState((old) => old && { ...old, download }))
    load().then(
      () => {
        holdKeys()
        void backend.smallReady(id)
      },
      () => close(),
    )
    return stop
  }, [id, load])

  const theme = state?.settings.theme ?? 'system'
  useEffect(() => {
    document.documentElement.style.colorScheme = theme === 'system' ? 'light dark' : theme
  }, [theme])

  useEffect(() => {
    const keyDown = (event: KeyboardEvent): void => {
      if (event.key !== 'Escape' || event.defaultPrevented) return
      // An open list or calendar closes first.
      if (!document.querySelector('[popover=auto]:popover-open')) close()
    }
    window.addEventListener('keydown', keyDown)
    return () => window.removeEventListener('keydown', keyDown)
  }, [])

  const title = titleOf(download)
  const progress = download && progressOf(download)
  const percent = download?.status === 'active' && progress ? `${Math.floor(progress * 100)}% ` : ''
  const name = download?.name ?? ''
  useEffect(() => {
    // The taskbar shows it, also while the window is minimised.
    if (inDesktop) void Window.SetTitle(name ? `${percent}${name}` : title)
  }, [percent, name, title])

  return (
    <div className="small">
      <header className="small-bar">
        <Logo size={16} />
        <h1>{title}</h1>
        <button
          className="small-open"
          title="Go on in the window of Cosmic, with all options"
          onClick={() => void run(() => backend.openInCosmic(id, []))}
        >
          Open in Cosmic
        </button>
        {drawsWindowButtons && <WindowButtons fixed />}
      </header>
      {state &&
        (download ? <Running download={download} /> : <Asking id={id} state={state} onAdded={load} />)}
      <Toast />
    </div>
  )
}

function titleOf(download: Download | undefined): string {
  switch (download?.status) {
    case undefined:
      return 'New download'
    case 'active':
      return 'Downloading'
    case 'failed':
      return 'Download failed'
    case 'finished':
      return 'Download finished'
    default:
      return stateOf(download!)
  }
}

/** The state before the download, with the form of the popup in Cosmic. */
function Asking(props: { id: string; state: SmallState; onAdded: () => Promise<void> }) {
  const { id, state, onAdded } = props
  const { staged, stage, change, unstage, askQualities } = useStaged(() => false)
  useEffect(() => stage([state.link]), [stage, state.link])
  useRoomForPanels()

  // Several files need room to choose from, and the video tools are set up in Cosmic.
  const large = staged.length > 1 || staged.some(({ info }) => info?.needsTools)
  const links = useRef(staged)
  links.current = staged
  useEffect(() => {
    if (large) void run(() => backend.openInCosmic(id, links.current.map(toLink)))
  }, [large, id])

  return (
    <div className="small-body">
      {staged.length > 0 && (
        <AddForm
          staged={staged.slice(0, 1)}
          downloads={NOTHING}
          settings={state.settings}
          tools={NO_TOOLS}
          onInstallTools={() => {}}
          onStage={stage}
          onChange={change}
          onUnstage={unstage}
          onOpen={askQualities}
          onPickFolder={(current) => backend.pickFolder(current)}
          onDownload={async ([entry]) =>
            (await run(() => backend.addFromSmall(id, entry!))) ? [] : undefined
          }
          onAdded={() => void onAdded()}
          onCancel={close}
        />
      )}
    </div>
  )
}

const NOTHING: Download[] = []
const NO_TOOLS: ToolsStatus = { ready: true, installing: false, received: 0, size: 0 }
/** A name that only comes from the link is no use to anybody. */
const toLink = ({ url, name, renamed }: StagedLink): BrowserLink => ({ url, name: renamed ? name : '' })

/** The calendar is higher than this window, so the window grows below the form while it is open. */
function useRoomForPanels(): void {
  useEffect(() => {
    if (!inDesktop) return
    let timer: number | undefined
    const toggle = (event: Event): void => {
      if (!(event.target as Element).classList.contains('snooze')) return
      clearTimeout(timer)
      const open = (event as ToggleEvent).newState === 'open'
      // It still fades out.
      timer = window.setTimeout(() => void Window.SetSize(WIDTH, open ? TALL : HEIGHT), open ? 0 : 160)
    }
    window.addEventListener('beforetoggle', toggle, true)
    return () => {
      window.removeEventListener('beforetoggle', toggle, true)
      clearTimeout(timer)
      void Window.SetSize(WIDTH, HEIGHT)
    }
  }, [])
}

/** The states after that: on its way, waiting, failed, or finished. */
function Running({ download }: { download: Download }) {
  const { name, status, failure, folder } = download
  const finished = status === 'finished'
  const ids = [download.id]
  /** The person wants to throw it away, and has to say so twice. */
  const [asking, setAsking] = useState(false)
  // The question is about the state it was asked in.
  useEffect(() => setAsking(false), [status])

  const snoozed = isSnoozed(download)
  const progress = progressOf(download)
  const average = averageOf(download)

  return (
    <div className="small-body">
      <Head
        icon={
          <>
            <FileIcon name={name} kind={download.kind} size={52} />
            {finished && <Check className="small-check" size={18} strokeWidth={3} aria-hidden />}
          </>
        }
        url={download.url}
      >
        <p className="small-name" title={name}>
          {name}
        </p>
        <span>{formatAmount(download)}</span>
      </Head>
      {finished ? (
        <div key="finished" className="small-middle" role="status">
          <p>
            {average > 0
              ? `Done in ${formatDuration(download.seconds)}, at ${formatSpeed(average)}`
              : 'Your file is ready'}
          </p>
          <p className="small-place" title={folder}>
            {folder}
          </p>
        </div>
      ) : failure ? (
        <div key="failed" className="small-middle" role="alert">
          <p className="small-problem">
            {failure.message} <span>{failure.advice}</span>
          </p>
        </div>
      ) : (
        <div key="running" className="small-middle">
          {download.parts.length > 0 ? (
            <Strip download={download} />
          ) : (
            <Bar label={`Progress of ${name}`} progress={progress} active={status === 'active'} />
          )}
          <p className="small-numbers">
            <span>
              {progress !== undefined && <strong>{Math.floor(progress * 100)}%</strong>}
              {snoozed
                ? `Starts ${formatSoon(download.startAt!)}`
                : status === 'active'
                  ? timeLeftOf(download)
                  : ''}
            </span>
            <StateLabel download={download} />
          </p>
        </div>
      )}
      {asking ? (
        <div className="small-actions">
          <p>{finished ? 'Delete this file?' : 'Stop and delete it?'}</p>
          <button className="button" autoFocus onClick={() => setAsking(false)}>
            Keep
          </button>
          <button
            className="button button-danger"
            onClick={() =>
              void run(() => backend.remove(ids, { deleteFiles: true })).then((worked) => worked && close())
            }
          >
            {finished ? 'Delete file' : 'Stop'}
          </button>
        </div>
      ) : (
        <div className="small-actions">
          <button
            className="icon-button"
            aria-label={finished ? 'Delete' : 'Cancel the download'}
            title={finished ? 'Delete' : 'Cancel the download'}
            onClick={() => setAsking(true)}
          >
            <Trash2 size={16} />
          </button>
          <span className="small-space" />
          {finished ? (
            <>
              <button className="button" onClick={() => void run(() => backend.showInFolder(download.id))}>
                <FolderOpen size={15} /> Show in folder
              </button>
              <button
                className="button button-primary"
                onClick={() => void run(() => backend.open(download.id)).then((worked) => worked && close())}
              >
                <ExternalLink size={15} /> Open
              </button>
            </>
          ) : status === 'active' || status === 'queued' ? (
            <>
              <button className="button" onClick={() => void run(() => backend.pause(ids))}>
                <Pause size={15} /> Pause
              </button>
              {(snoozed || (status === 'queued' && download.oneByOne)) && (
                <button
                  className="button button-primary"
                  onClick={() => void run(() => backend.startNow(ids))}
                >
                  <Play size={15} /> Start now
                </button>
              )}
            </>
          ) : (
            <button className="button button-primary" onClick={() => void run(() => backend.resume(ids))}>
              {status === 'failed' ? <RotateCw size={15} /> : <Play size={15} />}
              {status === 'failed' ? 'Try again' : 'Resume'}
            </button>
          )}
        </div>
      )}
    </div>
  )
}

/** The file and where it comes from. The first child is its name, the second goes next to the website. */
function Head({ icon, url, children }: { icon: ReactNode; url: string; children: [ReactNode, ReactNode] }) {
  return (
    <div className="small-head">
      <span className="small-icon">{icon}</span>
      {children[0]}
      <p className="add-facts">
        <span title={url}>
          <SiteIcon url={url} size={14} />
          {siteOf(url).name}
        </span>
        {children[1]}
      </p>
    </div>
  )
}
