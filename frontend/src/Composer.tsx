import { ArrowDown, Folder, LoaderCircle, TriangleAlert, X } from 'lucide-react'
import { type ClipboardEvent, type KeyboardEvent, useState } from 'react'
import type { Download, OwnLimit, QualityId, Settings, ToolsStatus } from './backend/types'
import { ConnectionsSelect } from './ConnectionsSelect'
import { formatBytes, formatClock } from './format'
import { LimitField } from './LimitField'
import { findLinks } from './links'
import { fitQuality, qualitiesOf } from './quality'
import { QualitySelect } from './QualitySelect'
import { SiteIcon } from './SiteIcon'
import type { StagedLink } from './staged'
import { VideoSetup } from './VideoSetup'

export interface BatchOptions {
  folder: string
  connections: number
  speedLimit: OwnLimit
  /** For the videos among the links. */
  quality: QualityId
}

interface Props {
  staged: StagedLink[]
  downloads: Download[]
  settings: Settings
  tools: ToolsStatus
  onInstallTools: () => void
  dropping: boolean
  onStage: (urls: string[]) => void
  onRename: (url: string, name: string) => void
  onUnstage: (url: string) => void
  onError: (message: string) => void
  onPickFolder: (current: string) => Promise<string | undefined>
  onDownload: (links: StagedLink[], options: BatchOptions) => Promise<void>
}

const folderName = (path: string): string => path.split(/[\\/]/).filter(Boolean).at(-1) ?? path

export function Composer(props: Props) {
  const { staged, downloads, settings, tools, dropping, onStage, onError } = props
  const [text, setText] = useState('')
  // Undefined means "whatever the settings say", for this batch only.
  const [folder, setFolder] = useState<string>()
  const [connections, setConnections] = useState<number>()
  const [speedLimit, setSpeedLimit] = useState<OwnLimit>(null)
  const [chosen, setChosen] = useState<QualityId>()

  const quality = chosen ?? settings.videoQuality
  const usable = staged.filter((link) => !link.problem && !link.info?.needsTools && link.name.trim())
  const videos = usable.filter((link) => link.info?.video)
  const choices = qualitiesOf(videos.map((link) => link.info!))
  const total = usable.reduce((sum, link) => sum + (sizeOf(link, quality) ?? 0), 0)

  const stageText = (value: string): boolean => {
    const links = findLinks(value)
    if (links.length === 0) return false
    onStage(links)
    setText('')
    return true
  }

  const submit = async (): Promise<void> => {
    if (text.trim()) {
      if (!stageText(text)) onError('That is not a web link. Links start with http:// or https://.')
      return
    }
    if (usable.length === 0) return
    await props.onDownload(usable, {
      folder: folder ?? settings.folder,
      connections: connections ?? settings.connections,
      speedLimit,
      quality,
    })
    setChosen(undefined)
    setFolder(undefined)
    setConnections(undefined)
    setSpeedLimit(null)
  }

  const paste = (event: ClipboardEvent): void => {
    if (!text.trim() && stageText(event.clipboardData.getData('text'))) event.preventDefault()
  }

  const keyDown = (event: KeyboardEvent): void => {
    if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing) return
    event.preventDefault()
    void submit()
  }

  const label = usable.length > 1 ? `Download ${usable.length} files` : 'Download'

  return (
    <form
      className="composer"
      data-dropping={dropping || undefined}
      onSubmit={(event) => {
        event.preventDefault()
        void submit()
      }}
    >
      {staged.some((link) => link.info?.needsTools) && (
        <VideoSetup tools={tools} onInstall={props.onInstallTools} />
      )}
      {staged.length > 0 && (
        <ul className="staged">
          {staged.map((link) => (
            <li key={link.url} title={link.url} data-problem={Boolean(link.problem) || undefined}>
              {link.problem ? (
                <TriangleAlert size={16} aria-hidden />
              ) : link.info ? (
                <SiteIcon url={link.url} size={16} />
              ) : (
                <LoaderCircle size={16} className="spin" aria-hidden />
              )}
              <input
                aria-label="File name"
                value={link.name}
                spellCheck={false}
                onChange={(event) => props.onRename(link.url, event.target.value)}
              />
              <span className="staged-note">{noteFor(link, downloads, quality)}</span>
              <button
                type="button"
                className="icon-button"
                aria-label={`Remove ${link.name}`}
                onClick={() => props.onUnstage(link.url)}
              >
                <X size={14} />
              </button>
            </li>
          ))}
        </ul>
      )}
      <textarea
        id="links"
        aria-label="Links to download"
        rows={1}
        value={text}
        autoFocus
        spellCheck={false}
        placeholder={
          dropping ? 'Drop to add' : staged.length ? 'Paste another link' : 'Paste one or more links'
        }
        onChange={(event) => setText(event.target.value)}
        onPaste={paste}
        onKeyDown={keyDown}
      />
      <div className="composer-actions">
        <button
          type="button"
          className="button button-quiet"
          title={`Save to ${folder ?? settings.folder}`}
          onClick={async () => setFolder((await props.onPickFolder(folder ?? settings.folder)) ?? folder)}
        >
          <Folder size={15} aria-hidden />
          <span className="folder-name">{folderName(folder ?? settings.folder)}</span>
        </button>
        {videos.length > 0 && (
          <QualitySelect
            className="select-quiet quality-select"
            choices={choices}
            value={fitQuality(choices, quality)}
            onChange={setChosen}
          />
        )}
        <ConnectionsSelect
          className="select-quiet"
          value={connections ?? settings.connections}
          onChange={setConnections}
        />
        <LimitField
          className="select-quiet"
          value={speedLimit}
          globalLimit={settings.speedLimit}
          onChange={setSpeedLimit}
        />
        {total > 0 && usable.length > 1 && <span className="composer-total">{formatBytes(total)}</span>}
        <button
          type="submit"
          className="button button-primary button-send"
          disabled={usable.length === 0 && !text.trim()}
        >
          {label} <ArrowDown size={15} aria-hidden />
        </button>
      </div>
    </form>
  )
}

/** About how large the download will be. Only a file has an exact size before it starts. */
function sizeOf({ info }: StagedLink, quality: QualityId): number | undefined {
  if (!info?.video) return info?.size
  const fitting = fitQuality(info.qualities, quality)
  return info.qualities?.find(({ id }) => id === fitting)?.size
}

function noteFor(link: StagedLink, downloads: Download[], quality: QualityId): string {
  if (link.problem) return link.problem
  if (!link.name.trim()) return 'Give the file a name'
  if (downloads.some((download) => download.url === link.url)) return 'Already in your list'
  if (!link.info) return 'Checking'
  if (link.info.needsTools) return 'Waiting for the setup'
  if (link.info.video) {
    const size = sizeOf(link, quality)
    const { seconds } = link.info
    return [seconds && formatClock(seconds), size && `about ${formatBytes(size)}`].filter(Boolean).join(', ')
  }
  return link.info.size ? formatBytes(link.info.size) : 'Size unknown'
}
