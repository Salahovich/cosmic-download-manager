import {
  Bell,
  Clapperboard,
  Download as DownloadIcon,
  Folder,
  Gauge,
  History,
  Info,
  Globe,
  type LucideIcon,
  Magnet,
  Palette,
  Router,
  SlidersHorizontal,
} from 'lucide-react'
import { type ReactNode, useEffect, useState } from 'react'
import type { Run } from './App'
import { backend } from './backend'
import type {
  AppState,
  Density,
  Download,
  Layout,
  OwnLimit,
  Settings,
  Theme,
  ToolsStatus,
} from './backend/types'
import { BrowsersSection } from './BrowsersSection'
import { ConnectionsField } from './ConnectionsField'
import { Dialog } from './Dialog'
import { FileIcon } from './FileIcon'
import { folderName, formatBytes, formatLimit, formatWhen } from './format'
import { LimitField, MB, SpeedInput } from './LimitField'
import { Logo } from './Logo'
import { ProxyFields } from './ProxyFields'
import { QualitySelect } from './QualitySelect'
import { RemoveDialog } from './RemoveDialog'
import { Select } from './Select'
import { Titlebar } from './Titlebar'
import { TorrentsSection } from './TorrentsSection'
import { noteOf, titleOf, useUpdates } from './updates'

/** Five years, for everything that was ever counted. */
const ALL_DAYS = 5 * 365

export type Section =
  | 'general'
  | 'appearance'
  | 'downloads'
  | 'browsers'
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
  run: Run
}

export interface SectionProps {
  settings: Settings
  tools: ToolsStatus
  downloads: Download[]
  save: (changes: Partial<Settings>) => void
  run: Run
}

export function SettingsPage({ state, section, onSection, run }: PageProps) {
  const props: SectionProps = {
    settings: state.settings,
    tools: state.tools,
    downloads: state.downloads,
    save: (changes) => void run(() => backend.updateSettings(changes)),
    run,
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
  videos: VideosSection,
  torrents: TorrentsSection,
  speed: SpeedSection,
  network: NetworkSection,
  files: FilesSection,
  notifications: NotificationsSection,
  history: HistorySection,
  about: AboutSection,
}

export function Setting({
  title,
  note,
  children,
}: {
  title: string
  note?: ReactNode
  children?: ReactNode
}) {
  return (
    <div className="setting">
      <div>
        <h3>{title}</h3>
        {note && <p>{note}</p>}
      </div>
      {children}
    </div>
  )
}

export function Switch(props: { label: string; checked: boolean; onChange: (checked: boolean) => void }) {
  return (
    <input
      type="checkbox"
      role="switch"
      className="switch"
      aria-label={props.label}
      checked={props.checked}
      onChange={(event) => props.onChange(event.target.checked)}
    />
  )
}

function Segments<Key extends string>(props: {
  label: string
  options: Record<Key, string>
  value: Key
  onChange: (value: Key) => void
}) {
  return (
    <div className="segments" role="radiogroup" aria-label={props.label}>
      {(Object.keys(props.options) as Key[]).map((key) => (
        <label key={key}>
          <input
            type="radio"
            name={props.label}
            checked={props.value === key}
            onChange={() => props.onChange(key)}
          />
          {props.options[key]}
        </label>
      ))}
    </div>
  )
}

function GeneralSection({ settings, save }: SectionProps) {
  return (
    <>
      <Setting
        title="Start with Windows"
        note="Cosmic opens quietly in the tray and continues your downloads."
      >
        <Switch
          label="Start with Windows"
          checked={settings.startWithSystem}
          onChange={(startWithSystem) => save({ startWithSystem })}
        />
      </Setting>
      <Setting
        title="Keep the computer awake"
        note="It does not go to sleep while something is downloading. The screen can still turn off."
      >
        <Switch
          label="Keep the computer awake"
          checked={settings.keepAwake}
          onChange={(keepAwake) => save({ keepAwake })}
        />
      </Setting>
      <Setting title="Offer copied links" note="Copy a link, come back here, and add it with one click.">
        <Switch
          label="Offer copied links"
          checked={settings.offerCopiedLinks}
          onChange={(offerCopiedLinks) => save({ offerCopiedLinks })}
        />
      </Setting>
    </>
  )
}

const THEMES: Record<Theme, string> = { system: 'System', light: 'Light', dark: 'Dark' }
const LAYOUTS: Record<Layout, string> = { list: 'List', cards: 'Icons' }
const DENSITIES: Record<Density, string> = { comfortable: 'Comfortable', compact: 'Compact' }

function AppearanceSection({ settings, save }: SectionProps) {
  return (
    <>
      <Setting title="Theme" note="System follows the colours of Windows.">
        <Segments
          label="Theme"
          options={THEMES}
          value={settings.theme}
          onChange={(theme) => save({ theme })}
        />
      </Setting>
      <Setting title="View" note="Icons show the progress as a circle around each file.">
        <Segments
          label="View"
          options={LAYOUTS}
          value={settings.layout}
          onChange={(layout) => save({ layout })}
        />
      </Setting>
      <Setting title="Rows" note="Compact fits more downloads on the screen.">
        <Segments
          label="Rows"
          options={DENSITIES}
          value={settings.density}
          onChange={(density) => save({ density })}
        />
      </Setting>
      <Setting title="Total speed" note="A graph of the last minute above your downloads.">
        <Switch
          label="Total speed"
          checked={settings.showSpeed}
          onChange={(showSpeed) => save({ showSpeed })}
        />
      </Setting>
    </>
  )
}

function DownloadsSection({ settings, save }: SectionProps) {
  return (
    <>
      <Setting title="Downloads at the same time" note="The rest wait their turn.">
        <Select
          label="Downloads at the same time"
          value={settings.simultaneous}
          choices={[1, 2, 3, 4, 5, 6, 8, 10].map((value) => ({ value, name: String(value) }))}
          onChange={(simultaneous) => save({ simultaneous })}
        />
      </Setting>
      <Setting
        title="Connections for each file"
        note="Automatic picks a number that suits the size and the server."
      >
        <ConnectionsField value={settings.connections} onChange={(connections) => save({ connections })} />
      </Setting>
      <Setting
        title="Before a download fails"
        note="Tries in a row that bring nothing. Each one waits a little longer."
      >
        <Select
          label="Tries before a download fails"
          value={settings.tries}
          choices={[1, 3, 5, 10, 20].map((value) => ({
            value,
            name: value === 1 ? '1 try' : `${value} tries`,
          }))}
          onChange={(tries) => save({ tries })}
        />
      </Setting>
      <Setting
        title="Security check"
        note="Your antivirus looks at every file when it is complete. Cosmic also checks that it is what its name says, and who made a program. A dangerous file is not opened."
      >
        <Switch
          label="Security check"
          checked={settings.securityCheck}
          onChange={(securityCheck) => save({ securityCheck })}
        />
      </Setting>
    </>
  )
}

function VideosSection({ settings, tools, save, run }: SectionProps) {
  const { signIn } = settings
  const file = signIn !== '' && signIn !== 'firefox'
  const pickFile = (): Promise<boolean> =>
    run(async () => {
      const picked = await backend.pickCookies()
      if (picked) await backend.updateSettings({ signIn: picked })
    })
  return (
    <>
      <Setting title="Quality" note="If a video does not have it, Cosmic takes the next lower one.">
        <QualitySelect value={settings.videoQuality} onChange={(videoQuality) => save({ videoQuality })} />
      </Setting>
      <Setting
        title="Your sign-in"
        note={
          <>
            Some videos are only for people who are signed in. Cosmic can use the sign-in of Firefox. Chrome
            and Edge keep theirs locked, but a browser extension can save them as a cookies.txt file.
            {file && <span className="path">{signIn}</span>}
          </>
        }
      >
        <Select
          label="Your sign-in"
          value={file ? 'file' : signIn}
          choices={[
            { value: '', name: 'Not used' },
            { value: 'firefox', name: 'From Firefox' },
            { value: 'file', name: 'From a cookies.txt file' },
          ]}
          onChange={(value) => (value === 'file' ? void pickFile() : save({ signIn: value }))}
        />
      </Setting>
      <Setting title="Video tools" note={toolsNote(tools)}>
        <button
          className="button"
          disabled={tools.installing}
          onClick={() => run(() => backend.installTools())}
        >
          {tools.installing ? 'Working' : tools.ready ? 'Update now' : 'Set up'}
        </button>
      </Setting>
      <p className="settings-none">
        Cosmic never copies videos that are locked with DRM, such as those on Netflix. Download only what you
        are allowed to keep.
      </p>
    </>
  )
}

function toolsNote(tools: ToolsStatus): string {
  if (tools.problem) return tools.problem
  if (tools.installing) {
    return tools.received
      ? `${formatBytes(tools.received)} of ${formatBytes(tools.size)}`
      : 'Looking for the newest version.'
  }
  if (!tools.ready)
    return `yt-dlp, Deno and FFmpeg read pages and join videos. ${formatBytes(tools.size)}, once.`
  const checked = tools.checked ? ` Last checked: ${formatWhen(tools.checked)}.` : ''
  return `Ready. yt-dlp updates itself once a day, because sites change often.${checked}`
}

function SpeedSection({ settings, downloads, save, run }: SectionProps) {
  /** Empty for a moment while the person types another one. */
  const [limit, setLimit] = useState<OwnLimit>(settings.speedLimit || 5 * MB)
  const limited = settings.speedLimit > 0
  const own = downloads.filter((download) => download.speedLimit !== null && download.status !== 'finished')

  return (
    <>
      <Setting title="Global limit" note="Shared by all downloads that have no limit of their own.">
        <div className="limit" onBlur={() => limit || setLimit(settings.speedLimit || 5 * MB)}>
          {limited && (
            <SpeedInput
              label="Global speed limit"
              value={limit}
              onChange={(next) => {
                setLimit(next)
                if (next) save({ speedLimit: next })
              }}
            />
          )}
          <Switch
            label="Global limit"
            checked={limited}
            onChange={(checked) => save({ speedLimit: checked ? limit || 5 * MB : 0 })}
          />
        </div>
      </Setting>
      <div className="settings-group">
        <h3>Limits for single downloads</h3>
        <p className="note">
          A download&apos;s own limit replaces the global one, even when it is higher. Set it when you add the
          download, or later with Edit.
        </p>
        {own.length > 0 ? (
          <ul className="own-limits">
            {own.map((download) => (
              <OwnLimitLine
                key={download.id}
                download={download}
                globalLimit={settings.speedLimit}
                onSave={(speedLimit) => run(() => backend.edit([download.id], { speedLimit }))}
              />
            ))}
          </ul>
        ) : (
          <p className="settings-none">
            Every download follows the global limit{limited ? ` of ${formatLimit(settings.speedLimit)}` : ''}.
          </p>
        )}
      </div>
    </>
  )
}

/** Saves when the person is done, because a download without a limit of its own leaves the list. */
function OwnLimitLine(props: { download: Download; globalLimit: number; onSave: (limit: OwnLimit) => void }) {
  const { download, globalLimit, onSave } = props
  const [limit, setLimit] = useState(download.speedLimit)
  return (
    <li
      onBlur={() => limit !== download.speedLimit && onSave(limit)}
      onKeyDown={(event) => event.key === 'Enter' && (event.target as HTMLElement).blur()}
    >
      <FileIcon name={download.name} kind={download.kind} torrent={download.torrent} size={26} />
      <span className="own-limit-name" title={download.name}>
        {download.name}
      </span>
      <LimitField value={limit} globalLimit={globalLimit} onChange={setLimit} />
    </li>
  )
}

function NetworkSection({ settings, save, run }: SectionProps) {
  return (
    <>
      <Setting
        title="Proxy"
        note="A server between you and the internet. Most people do not have one, except at work."
      >
        <Select
          label="Proxy"
          value={settings.proxy}
          choices={[
            { value: 'system', name: 'Same as Windows' },
            { value: 'none', name: 'No proxy' },
            { value: 'own', name: 'Another one' },
          ]}
          onChange={(proxy) => save({ proxy })}
        />
      </Setting>
      {settings.proxy === 'own' && <ProxyFields settings={settings} run={run} />}
      <p className="settings-none">
        When the internet is gone, your downloads wait and go on by themselves once it is back.
      </p>
    </>
  )
}

function FilesSection({ settings, save, run }: SectionProps) {
  return (
    <>
      <Setting
        title="Save to"
        note={
          <span className="path" title={settings.folder}>
            {folderName(settings.folder)}
          </span>
        }
      >
        <button
          className="button"
          onClick={() =>
            run(async () => {
              const folder = await backend.pickFolder(settings.folder)
              if (folder) await backend.updateSettings({ folder })
            })
          }
        >
          Change
        </button>
      </Setting>
      <Setting
        title="Sort into folders by type"
        note="Videos go to a Video folder, music to a Music folder, and so on."
      >
        <Switch
          label="Sort into folders by type"
          checked={settings.sortByKind}
          onChange={(sortByKind) => save({ sortByKind })}
        />
      </Setting>
    </>
  )
}

function NotificationsSection({ settings, save }: SectionProps) {
  return (
    <>
      <Setting title="When a download finishes">
        <Switch
          label="Notify when a download finishes"
          checked={settings.notifyWhenFinished}
          onChange={(notifyWhenFinished) => save({ notifyWhenFinished })}
        />
      </Setting>
      <Setting title="When a download fails">
        <Switch
          label="Notify when a download fails"
          checked={settings.notifyWhenFailed}
          onChange={(notifyWhenFailed) => save({ notifyWhenFailed })}
        />
      </Setting>
    </>
  )
}

function HistorySection({ downloads, run }: SectionProps) {
  const [asking, setAsking] = useState(false)
  const [cleared, setCleared] = useState(false)
  const [counted, setCounted] = useState(true)
  const [removing, setRemoving] = useState(false)
  useEffect(() => {
    let current = true
    void backend.getStats(ALL_DAYS).then(({ bytes }) => current && setCounted(bytes > 0))
    return () => void (current = false)
  }, [])
  const finished = downloads.filter((download) => download.status === 'finished')
  return (
    <>
      <Setting
        title="Finished downloads"
        note={
          finished.length
            ? 'Clears them from the list. Your files and the statistics stay.'
            : 'There are none in the list.'
        }
      >
        <button className="button" disabled={finished.length === 0} onClick={() => setRemoving(true)}>
          Clear list
        </button>
      </Setting>
      {removing && (
        <RemoveDialog downloads={finished} deleteFiles={false} run={run} onClose={() => setRemoving(false)} />
      )}
      <Setting
        title="Statistics"
        note={
          cleared
            ? 'Cleared. Counting starts again with your next download.'
            : counted
              ? 'Kept only on this computer.'
              : 'Nothing is counted yet.'
        }
      >
        <button className="button" disabled={cleared || !counted} onClick={() => setAsking(true)}>
          Clear statistics
        </button>
      </Setting>
      {asking && (
        <Dialog title="Clear statistics?" onClose={() => setAsking(false)}>
          {(close) => (
            <>
              <p className="dialog-text">
                All speeds, records and totals are deleted. This cannot be undone. Your files and downloads
                stay.
              </p>
              <div className="dialog-actions">
                <button className="button" data-focus onClick={close}>
                  Keep
                </button>
                <button
                  className="button button-danger"
                  onClick={async () => {
                    close()
                    setCleared(await run(() => backend.clearStats()))
                  }}
                >
                  Clear statistics
                </button>
              </div>
            </>
          )}
        </Dialog>
      )}
    </>
  )
}

const SHORTCUTS: [keys: string, does: string][] = [
  ['Ctrl V', 'Add the links you copied'],
  ['Ctrl N', 'Add a new download'],
  ['Ctrl F', 'Search downloads'],
  ['Ctrl A', 'Select all downloads in the list'],
  ['Ctrl click', 'Select one more download'],
  ['Shift click', 'Select everything up to here'],
  ['Delete', 'Remove the selected downloads'],
  ['Esc', 'Clear the selection'],
]

function AboutSection({ settings, save, run }: SectionProps) {
  const update = useUpdates()
  const [licences, setLicences] = useState<string>()
  return (
    <>
      <div className="about">
        <Logo size={40} />
        <div>
          <h3>Cosmic {__APP_VERSION__}</h3>
          <p className="note">
            Website logos are trademarks of their owners. They show where a file came from, nothing more.
          </p>
        </div>
      </div>
      {update?.possible && (
        <>
          <Setting title={titleOf(update)} note={noteOf(update, settings.autoUpdate)}>
            {update.ready ? (
              <button
                className="button button-primary"
                onClick={() => void run(() => backend.installUpdate())}
              >
                Restart now
              </button>
            ) : (
              <button
                className="button"
                disabled={update.looking}
                onClick={() => void run(() => backend.lookForUpdate())}
              >
                Check now
              </button>
            )}
          </Setting>
          <Setting
            title="Update by itself"
            note="Looks twice a day, and installs a new version when you quit Cosmic."
          >
            <Switch
              label="Update by itself"
              checked={settings.autoUpdate}
              onChange={(autoUpdate) => save({ autoUpdate })}
            />
          </Setting>
        </>
      )}
      <div className="settings-group">
        <h3>Keyboard</h3>
        <dl className="shortcuts">
          {SHORTCUTS.map(([keys, does]) => (
            <div key={keys}>
              <dt>
                {keys.split(' ').map((key) => (
                  <kbd key={key}>{key}</kbd>
                ))}
              </dt>
              <dd>{does}</dd>
            </div>
          ))}
        </dl>
      </div>
      <Setting title="Licences" note="Cosmic contains free software by many people.">
        <button
          className="button"
          onClick={() => void run(async () => setLicences(await (await fetch('/licenses.txt')).text()))}
        >
          Show
        </button>
      </Setting>
      {licences && (
        <Dialog title="Licences" className="licences" onClose={() => setLicences(undefined)}>
          {() => (
            // The keyboard can scroll it.
            <pre tabIndex={0} data-focus>
              {licences}
            </pre>
          )}
        </Dialog>
      )}
    </>
  )
}
