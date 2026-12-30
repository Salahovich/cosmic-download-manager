import { Window } from '@wailsio/runtime'
import { useCallback, useEffect, useRef, useState } from 'react'
import { backend } from '../backend'
import type { Download, SmallState } from '../backend/types'
import { agentTitle } from '../add/staged'
import { stateOf } from '../downloads/Row'
import { isBlocked, isChecking } from '../lib/checking'
import { drawsWindowButtons, inDesktop } from '../lib/desktop'
import { progressOf } from '../lib/format'
import { holdKeys } from '../lib/holdKeys'
import { still } from '../lib/motion'
import { Logo } from '../ui/Logo'
import { run } from '../ui/run'
import { useLanguage } from '../ui/useLanguage'
import { useTheme } from '../ui/useTheme'
import { Toast } from '../ui/Toast'
import { OpenButton, WindowButtons } from '../ui/WindowButtons'
import { Asking } from './Asking'
import { Running } from './Running'
import { useLanding } from './useLanding'
import { LOW, close, drawn, pause } from './window'
import { t } from '../lib/lang'

/**
 * The window of one download that came from a browser or an AI agent. It asks, shows the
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

  useTheme(state?.settings)
  useLanguage(state?.settings.language)

  useEffect(() => {
    const keyDown = (event: KeyboardEvent): void => {
      if (event.key !== 'Escape' || event.defaultPrevented) return
      // An open list or calendar closes first.
      if (!document.querySelector('[popover=auto]:popover-open')) close()
    }
    window.addEventListener('keydown', keyDown)
    return () => window.removeEventListener('keydown', keyDown)
  }, [])

  const title = (!download && state && agentTitle([state.link])) || titleOf(download)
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
      return t('New download')
    case 'active':
      return isChecking(download) ? t('Download complete') : t('Downloading')
    case 'failed':
      return t('Download failed')
    case 'finished':
      return isBlocked(download) ? t('Dangerous file') : t('Download complete')
    default:
      return stateOf(download!)
  }
}
