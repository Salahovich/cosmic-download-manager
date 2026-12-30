import { Window } from '@wailsio/runtime'
import { Check, ExternalLink, FolderOpen, Pause, Play, RotateCw, Trash2, X } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { AddForm } from './AddForm'
import { backend } from './backend'
import { isBlocked, isChecking, isComplete } from './checking'
import type { BrowserLink, Download, SmallState, ToolsStatus } from './backend/types'
import { drawsWindowButtons, inDesktop } from './desktop'
import { FileIcon } from './FileIcon'
import { averageOf, folderName, formatAmount, formatDuration, formatSpeed, progressOf } from './format'
import { holdKeys } from './holdKeys'
import { Logo } from './Logo'
import { still } from './motion'
import { Bar } from './Progress'
import { beneathOf, StateLabel, stateOf } from './Row'
import { SecurityMark } from './security'
import { SiteIcon } from './SiteIcon'
import { siteOf } from './sites'
import { isTorrent, listsFiles, type StagedLink } from './staged'
import { complain, Toast } from './Toast'
import { useLanding } from './useLanding'
import { useStaged } from './useStaged'
import { isSnoozed } from './waiting'
import { OpenButton, WindowButtons } from './WindowButtons'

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
 * It is only taller while there are files to choose from, or something to read about torrents.
 */
export function SmallWindow({ id }: { id: string }) {
  const [state, setState] = useState<SmallState>()
  /** True while it is hidden, and until its news is there after that. */
  const away = useRef(inDesktop)
  const download = useLanding(state?.download, away)
  /** What it showed first. That does not come in with a motion, because the window itself does. */
  const first = useRef<string>(undefined)

  const load = useCallback(() => backend.small(id).then(setState), [id])
  useEffect(() => {
    const stop = backend.onSmall(id, (download) => setState((old) => old && { ...old, download }))
    load().catch(close)
    return stop
  }, [id, load])

  /** Shows the window, once everything that belongs in it is there. */
  useEffect(
    () =>
      backend.onSmallVisible(id, async (visible) => {
        away.current = true
        if (!visible) return
        await drawn()
        setTimeout(() => (away.current = false), 300)
      }),
    [id],
  )

  const size = useCallback((height: number) => backend.sizeSmall(id, height, still.matches), [id])
  const isReady = useRef(false)
  const ready = useCallback(async () => {
    if (isReady.current) return
    isReady.current = true
    // Otherwise the text would change its letters in front of the person.
    await Promise.race([document.fonts.load('14px "DM Sans Variable"'), pause(300)]).catch(() => {})
    holdKeys()
    void backend.smallReady(id)
  }, [id])
  const running = Boolean(state?.download)
  useEffect(() => {
    if (!running) return
    void size(LOW)
    void ready()
  }, [running, ready, size])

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
  const percent =
    download?.status === 'active' && progress && !isChecking(download)
      ? `${Math.floor(progress * 100)}% `
      : ''
  const name = download?.name ?? ''
  useEffect(() => {
    // The taskbar shows it, also while the window is minimised.
    if (inDesktop) void Window.SetTitle(name ? `${percent}${name}` : title)
  }, [percent, name, title])

  const shows = state && (download?.status ?? 'new')
  first.current ??= shows

  const openInCosmic = (): void => void run(() => backend.openInCosmic(id, []))

  return (
    <div className="small" data-asking={(state && !download) || undefined}>
      <header className="small-bar">
        <Logo size={16} />
        <h1>{title}</h1>
        {drawsWindowButtons ? (
          <WindowButtons onOpen={openInCosmic} />
        ) : (
          <div className="window-buttons">
            <OpenButton onClick={openInCosmic} />
          </div>
        )}
      </header>
      {state &&
        (download ? (
          <Running download={download} first={first.current === shows} />
        ) : (
          <Asking id={id} state={state} onAdded={load} onReady={ready} onSize={size} />
        ))}
      <Toast />
    </div>
  )
}

function titleOf(download: Download | undefined): string {
  switch (download?.status) {
    case undefined:
      return 'New download'
    case 'active':
      return isChecking(download) ? 'Download complete' : 'Downloading'
    case 'failed':
      return 'Download failed'
    case 'finished':
      return isBlocked(download) ? 'Dangerous file' : 'Download complete'
    default:
      return stateOf(download!)
  }
}

/** The state before the download, with the form of the popup in Cosmic. */
function Asking(props: {
  id: string
  state: SmallState
  onAdded: () => Promise<void>
  /** Called when the form says what the file is, or when that takes too long to wait for. */
  onReady: () => Promise<void>
  /** Called with the height it needs. */
  onSize: (height: number) => Promise<void>
}) {
  const { id, state, onAdded, onReady, onSize } = props
  const { staged, stage, change, unstage, askQualities, lookInside, swap } = useStaged(
    () => false,
    state.link,
  )
  const known = staged.some(({ info, problem }) => info || problem)
  const [knowsTorrents, setKnowsTorrents] = useState(state.settings.knowsTorrents)
  const height = staged.some(listsFiles) ? TALL : staged.some(isTorrent) && !knowsTorrents ? NOTED : LOW
  const sized = useRef<Promise<void>>(undefined)
  useEffect(() => {
    sized.current = onSize(height)
  }, [height, onSize])
  useEffect(() => {
    // It has its size before anybody sees it.
    const timer = setTimeout(() => void sized.current?.then(onReady), known ? 0 : PATIENCE)
    return () => clearTimeout(timer)
  }, [known, onReady])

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
          settings={{ ...state.settings, knowsTorrents }}
          tools={NO_TOOLS}
          onInstallTools={() => {}}
          onKnowTorrents={() => {
            setKnowsTorrents(true)
            void run(() => backend.updateSettings({ knowsTorrents: true }))
          }}
          onStage={stage}
          onChange={change}
          onUnstage={unstage}
          onOpen={askQualities}
          onLookInside={lookInside}
          onSwapTorrent={swap}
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

/** Resolves when the page is on the screen: one frame to draw it, and one to know that it is drawn. */
const drawn = async (): Promise<void> => {
  // What changed while nobody saw it, such as the colours of the theme, only begins to move now. It is over at once.
  await frame()
  for (const animation of document.getAnimations()) {
    if (Number.isFinite(animation.effect?.getComputedTiming().endTime)) animation.finish()
  }
  await frame()
  await frame()
}
const frame = () => new Promise((resolve) => requestAnimationFrame(resolve))

/** The heights of the window, also in small.go: as always, with the notice about torrents, and with a list of files. */
const [LOW, NOTED, TALL] = [250, 344, 480]
/** A server that has not answered by then is asked in front of the person. In milliseconds. */
const PATIENCE = 500
const pause = (time: number) => new Promise((resolve) => setTimeout(resolve, time))

const NOTHING: Download[] = []
const NO_TOOLS: ToolsStatus = { ready: true, installing: false, received: 0, size: 0 }
/** A name that only comes from the link is no use to anybody. */
const toLink = ({ url, name, renamed }: StagedLink): BrowserLink => ({ url, name: renamed ? name : '' })

/** The states after that: on its way, waiting, failed, or finished. */
function Running({ download, first }: { download: Download; first: boolean }) {
  const { name, status, failure, folder } = download
  const checking = isChecking(download)
  const complete = isComplete(download)
  const blocked = complete && isBlocked(download)
  const ids = [download.id]
  /** The person wants to throw it away, and has to say so twice. */
  const [asking, setAsking] = useState(false)
  // The question is about the state it was asked in, and a check changes nothing about it.
  const about = complete ? 'finished' : status
  useEffect(() => setAsking(false), [about])

  const snoozed = isSnoozed(download)
  const beneath = beneathOf(download)
  const average = averageOf(download)
  // Before the first byte nobody knows the size, which is not the same as a file without one.
  const progress = progressOf(download) ?? (download.received > 0 ? undefined : 0)

  return (
    <div className="small-body" data-first={first || undefined}>
      <div className="add-one">
        <span className="add-icon small-icon">
          <FileIcon
            name={name}
            kind={download.kind}
            torrent={download.torrent ?? download.inside}
            size={52}
          />
          {blocked ? (
            <X className="small-check" data-bad size={18} strokeWidth={3} aria-hidden />
          ) : (
            complete && <Check className="small-check" size={18} strokeWidth={3} aria-hidden />
          )}
        </span>
        <h3 title={name}>{name}</h3>
        <p className="add-facts">
          <span title={download.url}>
            <SiteIcon url={download.url} size={14} />
            {siteOf(download.url).name}
          </span>
        </p>
        {complete ? (
          <span className="add-size">{formatAmount(download)}</span>
        ) : (
          <div className="small-side" data-status={status}>
            <StateLabel download={download} />
            {beneath && <span>{beneath}</span>}
          </div>
        )}
      </div>
      {complete ? (
        <div key="finished" className="small-middle" role="status">
          <p>
            {average > 0
              ? `Done in ${formatDuration(download.seconds)}, at ${formatSpeed(average)}`
              : 'Your file is ready'}
          </p>
          <div className="small-place">
            <SecurityMark download={download} size={14} />
            <span title={folder}>{folderName(folder)}</span>
          </div>
        </div>
      ) : failure ? (
        <div key="failed" className="small-middle" role="alert">
          <p className="small-problem">
            {failure.message} <span>{failure.advice}</span>
          </p>
        </div>
      ) : (
        <div key="running" className="small-middle">
          <p className="small-amount">
            {progress !== undefined && <strong>{Math.floor(progress * 100)}%</strong>}
            <span>{formatAmount(download)}</span>
          </p>
          <Bar label={`Progress of ${name}`} progress={progress} active={status === 'active'} />
        </div>
      )}
      {asking ? (
        <div className="small-actions">
          <p>{complete ? 'Delete this file?' : 'Stop and delete this download?'}</p>
          <button className="button" autoFocus onClick={() => setAsking(false)}>
            Keep
          </button>
          <button
            className="button button-danger"
            onClick={() =>
              void run(() => backend.remove(ids, { deleteFiles: true })).then((worked) => worked && close())
            }
          >
            Delete
          </button>
        </div>
      ) : (
        <div className="small-actions">
          <button className="button button-red" onClick={() => setAsking(true)}>
            <Trash2 size={15} /> Delete
          </button>
          <span className="small-space" />
          {complete ? (
            <>
              <button className="button" onClick={() => void run(() => backend.showInFolder(download.id))}>
                <FolderOpen size={15} /> Show in folder
              </button>
              {!blocked && (
                <button
                  className="button button-primary"
                  disabled={checking}
                  onClick={() =>
                    void run(() => backend.open(download.id)).then((worked) => worked && close())
                  }
                >
                  <ExternalLink size={15} /> Open
                </button>
              )}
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
