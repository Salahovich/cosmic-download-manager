import { ArrowDownToLine, ChartLine, CircleAlert, CircleCheck, List, Settings, Sparkles } from 'lucide-react'
import { type ReactNode, useRef } from 'react'
import type { Download, SpeedMode } from '../backend/types'
import { KindIcon } from '../icons/KindIcon'
import { Logo } from '../ui/Logo'
import { useSlidingMark } from '../ui/useSlidingMark'
import { inView, KINDS, type Page, type View, VIEW_NAMES } from '../lib/views'
import { t } from '../lib/lang'
import { SpeedModeSwitch } from './SpeedModeSwitch'

interface Props {
  downloads: Download[]
  page: Page
  onPage: (page: Page) => void
  speedMode: SpeedMode
  slowSpeed: number
  moderateSpeed: number
  onSpeedMode: (mode: SpeedMode) => void
  /** A newer Cosmic that is ready to be installed. */
  update?: string
  onUpdate: () => void
}

export function Sidebar({
  downloads,
  page,
  onPage,
  speedMode,
  slowSpeed,
  moderateSpeed,
  onSpeedMode,
  update,
  onUpdate,
}: Props) {
  const sidebar = useRef<HTMLElement>(null)
  useSlidingMark(sidebar, page)
  const count = (of: View): number =>
    downloads.reduce((total, download) => total + Number(inView(download, of)), 0)

  const entry = (to: Page, name: string, icon: ReactNode, amount?: number) => (
    <button
      key={to}
      className="view"
      data-page={to}
      data-name={name}
      aria-current={page === to || undefined}
      onClick={() => onPage(to)}
    >
      {icon}
      <span className="view-name">{name}</span>
      <span className="view-count">{amount || ''}</span>
    </button>
  )
  const view = (of: View, icon: ReactNode) => entry(of, VIEW_NAMES[of], icon, count(of))

  return (
    <aside ref={sidebar} className="sidebar">
      <div className="sidebar-inner">
        <div className="titlebar sidebar-title">
          <Logo size={20} />
          <span className="wordmark">Cosmic</span>
        </div>
        <nav className="views" aria-label={t('Downloads')}>
          <div data-marks>
            {view('all', <List size={16} aria-hidden />)}
            {view('unfinished', <ArrowDownToLine size={16} aria-hidden />)}
            {view('finished', <CircleCheck size={16} aria-hidden />)}
            {view('failed', <CircleAlert size={16} aria-hidden />)}
          </div>
          <h2 className="views-heading">{t('Categories')}</h2>
          <div data-marks>{KINDS.map((kind) => view(kind, <KindIcon kind={kind} />))}</div>
        </nav>
        <div className="sidebar-modes">
          <SpeedModeSwitch
            mode={speedMode}
            slowSpeed={slowSpeed}
            moderateSpeed={moderateSpeed}
            onChange={onSpeedMode}
          />
        </div>
        <nav className="sidebar-end" aria-label={t('Application')} data-marks>
          {update && (
            <button className="view view-update" data-name="Update ready" onClick={onUpdate}>
              <Sparkles size={16} aria-hidden />
              <span className="view-name">{t('Update ready')}</span>
              <span className="view-count">{update}</span>
            </button>
          )}
          {entry('stats', t('Statistics'), <ChartLine size={16} aria-hidden />)}
          {entry('settings', t('Settings'), <Settings size={16} aria-hidden />)}
        </nav>
      </div>
    </aside>
  )
}
