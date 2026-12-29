import { ArrowDown, Folder, LoaderCircle, TriangleAlert, X } from 'lucide-react'
import { type ClipboardEvent, type KeyboardEvent, useState } from 'react'
import type { Download, OwnLimit, Settings } from './backend/types'
import { ConnectionsSelect } from './ConnectionsSelect'
import { formatBytes } from './format'
import { LimitField } from './LimitField'
import { findLinks } from './links'
import { SiteIcon } from './SiteIcon'
import type { StagedLink } from './useStaged'

export interface BatchOptions {
  folder: string
  connections: number
  speedLimit: OwnLimit
}

interface Props {
  staged: StagedLink[]
  downloads: Download[]
  settings: Settings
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
  const { staged, downloads, settings, dropping, onStage, onError } = props
  const [text, setText] = useState('')
  // Undefined means "whatever the settings say", for this batch only.
  const [folder, setFolder] = useState<string>()
  const [connections, setConnections] = useState<number>()
  const [speedLimit, setSpeedLimit] = useState<OwnLimit>(null)

  const usable = staged.filter((link) => !link.problem && link.name.trim())
  const total = usable.reduce((sum, link) => sum + (link.info?.size ?? 0), 0)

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
    })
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
              <span className="staged-note">{noteFor(link, downloads)}</span>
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

function noteFor(link: StagedLink, downloads: Download[]): string {
  if (link.problem) return link.problem
  if (!link.name.trim()) return 'Give the file a name'
  if (downloads.some((download) => download.url === link.url)) return 'Already in your list'
  if (!link.info) return 'Checking'
  return link.info.size ? formatBytes(link.info.size) : 'Size unknown'
}
