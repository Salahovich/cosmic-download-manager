import { ArrowDownToLine, ChartLine, CircleAlert, CircleCheck, List, Settings } from 'lucide-react'
import type { ReactNode } from 'react'
import type { AppState } from './backend/types'
import { KindIcon } from './KindIcon'
import { Logo } from './Logo'
import { SpeedGraph } from './SpeedGraph'
import { useSpeedHistory } from './useSpeedHistory'
import { inView, KINDS, type Page, type View, VIEW_NAMES } from './views'

interface Props {
  state: AppState
  page: Page
  onPage: (page: Page) => void
  onLimit: () => void
}

export function Sidebar({ state, page, onPage, onLimit }: Props) {
  const speed = state.downloads.reduce((total, download) => total + download.speed, 0)
  const history = useSpeedHistory(speed)
  const count = (of: View): number => state.downloads.filter((download) => inView(download, of)).length
  const kinds = KINDS.filter((kind) => count(kind) > 0 || page === kind)

  const entry = (to: Page, name: string, icon: ReactNode, amount?: number) => (
    <button
      key={to}
      className="view"
      data-page={to}
      aria-current={page === to || undefined}
      onClick={() => onPage(to)}
    >
      {icon}
      <span>{name}</span>
      <span className="view-count">{amount || ''}</span>
    </button>
  )
  const view = (of: View, icon: ReactNode) => entry(of, VIEW_NAMES[of], icon, count(of))

  return (
    <aside className="sidebar">
      <div className="titlebar sidebar-title">
        <Logo size={20} />
        <span className="wordmark">Cosmic</span>
      </div>
      <nav className="views" aria-label="Downloads">
        {view('all', <List size={16} aria-hidden />)}
        {view('unfinished', <ArrowDownToLine size={16} aria-hidden />)}
        {view('finished', <CircleCheck size={16} aria-hidden />)}
        {view('failed', <CircleAlert size={16} aria-hidden />)}
        {kinds.length > 0 && <h2 className="views-heading">File types</h2>}
        {kinds.map((kind) => view(kind, <KindIcon kind={kind} />))}
      </nav>
      <SpeedGraph history={history} speed={speed} limit={state.settings.speedLimit} onLimit={onLimit} />
      <nav className="sidebar-end" aria-label="Application">
        {entry('stats', 'Statistics', <ChartLine size={16} aria-hidden />)}
        {entry('settings', 'Settings', <Settings size={16} aria-hidden />)}
      </nav>
    </aside>
  )
}
