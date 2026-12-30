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
import type { ReactNode } from 'react'
import { backend } from '../backend'
import type { AppState } from '../backend/types'
import { run } from '../ui/run'
import { Titlebar } from '../ui/Titlebar'
import { AboutSection } from './AboutSection'
import { AgentsSection } from './AgentsSection'
import { AppearanceSection } from './AppearanceSection'
import { BrowsersSection } from './BrowsersSection'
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
  general: { name: 'General', icon: SlidersHorizontal },
  appearance: { name: 'Appearance', icon: Palette },
  downloads: { name: 'Downloads', icon: DownloadIcon },
  browsers: { name: 'Browsers', icon: Globe },
  agents: { name: 'AI agents', icon: Bot },
  videos: { name: 'Video sites', icon: Clapperboard },
  torrents: { name: 'Torrents', icon: Magnet },
  speed: { name: 'Speed limits', icon: Gauge },
  network: { name: 'Network', icon: Router },
  files: { name: 'Files', icon: Folder },
  notifications: { name: 'Notifications', icon: Bell },
  history: { name: 'History', icon: History },
  about: { name: 'About', icon: Info },
}

interface PageProps {
  state: AppState
  section: Section
  onSection: (section: Section) => void
}

export function SettingsPage({ state, section, onSection }: PageProps) {
  const props: SectionProps = {
    settings: state.settings,
    tools: state.tools,
    downloads: state.downloads,
    save: (changes) => void run(() => backend.updateSettings(changes)),
  }
  const Content = CONTENT[section]
  return (
    <>
      <Titlebar title="Settings" />
      <div className="list">
        <div className="settings">
          <nav className="settings-nav" aria-label="Settings">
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
            <div className="settings-column">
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
