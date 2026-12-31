import {
  Bell,
  Bot,
  Clapperboard,
  Download as DownloadIcon,
  Folder,
  Gauge,
  Globe,
  History,
  Info,
  type LucideIcon,
  Magnet,
  Palette,
  Router,
  SlidersHorizontal,
} from 'lucide-react'
import { type ReactNode, useEffect, useRef } from 'react'
import { backend } from '../backend'
import type { AppState } from '../backend/types'
import { run } from '../ui/run'
import { Titlebar } from '../ui/Titlebar'
import { useSlidingMark } from '../ui/useSlidingMark'
import { AboutSection } from './AboutSection'
import { AgentsSection } from './AgentsSection'
import { AppearanceSection } from './AppearanceSection'
import { BrowsersSection } from './BrowsersSection'
import { prefetchSettings } from './cache'
import { DownloadsSection } from './DownloadsSection'
import { FilesSection } from './FilesSection'
import { GeneralSection } from './GeneralSection'
import { HistorySection } from './HistorySection'
import { NetworkSection } from './NetworkSection'
import { NotificationsSection } from './NotificationsSection'
import type { SectionProps } from './parts'
import { SpeedSection } from './SpeedSection'
import { TorrentsSection } from './TorrentsSection'
import { VideosSection } from './VideosSection'
import { t } from '../lib/lang'

export type Section =
  | 'general'
  | 'appearance'
  | 'downloads'
  | 'browsers'
  | 'agents'
  | 'videos'
  | 'torrents'
  | 'speed'
  | 'network'
  | 'files'
  | 'notifications'
  | 'history'
  | 'about'

const SECTIONS: Record<Section, { name: string; icon: LucideIcon }> = {
  general: { name: t('General'), icon: SlidersHorizontal },
  appearance: { name: t('Appearance'), icon: Palette },
  downloads: { name: t('Downloads'), icon: DownloadIcon },
  browsers: { name: t('Browsers'), icon: Globe },
  agents: { name: t('AI agents'), icon: Bot },
  videos: { name: t('Video sites'), icon: Clapperboard },
  torrents: { name: t('Torrents'), icon: Magnet },
  speed: { name: t('Speed limits'), icon: Gauge },
  network: { name: t('Network'), icon: Router },
  files: { name: t('Files'), icon: Folder },
  notifications: { name: t('Notifications'), icon: Bell },
  history: { name: t('History'), icon: History },
  about: { name: t('About'), icon: Info },
}

interface PageProps {
  state: AppState
  section: Section
  onSection: (section: Section) => void
}

export function SettingsPage({ state, section, onSection }: PageProps) {
  const nav = useRef<HTMLElement>(null)
  const list = useRef<HTMLDivElement>(null)
  useSlidingMark(nav, section)
  useEffect(() => {
    prefetchSettings()
  }, [])
  useEffect(() => {
    list.current?.scrollTo(0, 0)
  }, [section])
  const props: SectionProps = {
    settings: state.settings,
    tools: state.tools,
    downloads: state.downloads,
    save: (changes) => void run(() => backend.updateSettings(changes)),
  }
  const Content = CONTENT[section]
  return (
    <>
      <Titlebar title={t('Settings')} />
      <div ref={list} className="list">
        <div className="settings">
          <nav ref={nav} className="settings-nav" aria-label={t('Settings')} data-marks>
            {(Object.keys(SECTIONS) as Section[]).map((key) => {
              const { name, icon: Icon } = SECTIONS[key]
              return (
                <button
                  key={key}
                  className="view"
                  aria-current={key === section || undefined}
                  onClick={() => onSection(key)}
                >
                  <Icon size={16} aria-hidden />
                  <span>{name}</span>
                </button>
              )
            })}
          </nav>
          <div className="settings-content">
            <div key={section} className="settings-column">
              <h2>{SECTIONS[section].name}</h2>
              <Content {...props} />
            </div>
          </div>
        </div>
      </div>
    </>
  )
}

const CONTENT: Record<Section, (props: SectionProps) => ReactNode> = {
  general: GeneralSection,
  appearance: AppearanceSection,
  downloads: DownloadsSection,
  browsers: BrowsersSection,
  agents: AgentsSection,
  videos: VideosSection,
  torrents: TorrentsSection,
  speed: SpeedSection,
  network: NetworkSection,
  files: FilesSection,
  notifications: NotificationsSection,
  history: HistorySection,
  about: AboutSection,
}
