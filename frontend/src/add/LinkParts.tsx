import { FileDown, LoaderCircle, Magnet, PackageOpen } from 'lucide-react'
import type { QualityId } from '../backend/types'
import { TorrentFiles } from '../fields/TorrentFiles'
import { FileIcon } from '../icons/FileIcon'
import { qualitiesOf } from '../lib/quality'
import { Shut } from '../ui/Shut'
import { OptionFields } from './OptionFields'
import {
  fileOf,
  isArchive,
  isTorrent,
  listsFiles,
  noteOf,
  optionsOf,
  type Options,
  type StagedLink,
} from './staged'
import { t } from '../lib/lang'

/** What can be done with a link of the form. */
export interface LinkActions {
  /** Whether it is one of those that will be downloaded. */
  isChosen: (link: StagedLink) => boolean
  /** With range, does the same to everything between the last one and this one. */
  choose: (link: StagedLink, range: boolean) => void
  /** Opens or closes its own options. */
  open: (link: StagedLink, line: Element | null) => void
  change: (link: StagedLink, changes: Partial<StagedLink>) => void
  remove: (link: StagedLink) => void
  lookInside: (link: StagedLink) => void
  swapTorrent: (link: StagedLink) => void
  pickFolder: (current: string) => Promise<string | undefined>
}

/**
 * One link of the form. These parts are the same for the only link and for one
 * in the list. There can be thousands, so they get no more than they need.
 */
export interface LinkProps {
  link: StagedLink
  /** The options for all links. */
  common: Options
  globalLimit: number
  act: LinkActions
}

type PartProps = Pick<LinkProps, 'link' | 'act'>

export const LinkIcon = ({ act, link, size, quality }: PartProps & { size: number; quality: QualityId }) => (
  <span
    className="add-icon"
    data-flies={act.isChosen(link) || undefined}
    data-waiting={(!link.info && !link.problem) || undefined}
  >
    <FileIcon {...fileOf(link, quality)} size={size} />
  </span>
)

export const NameField = ({ act, link }: PartProps) => (
  <input
    className="add-name"
    aria-label={t('File name')}
    value={link.name}
    spellCheck={false}
    onChange={(event) => act.change(link, { name: event.target.value, renamed: true })}
  />
)

export const LinkOptions = ({ act, link, common, globalLimit }: LinkProps) => (
  <OptionFields
    options={optionsOf(link, common)}
    globalLimit={globalLimit}
    qualities={link.info?.video ? qualitiesOf([link.info]) : undefined}
    torrent={isTorrent(link)}
    onChange={(changes) => act.change(link, { own: { ...link.own, ...changes } })}
    onPickFolder={act.pickFolder}
  />
)

/** The files in a torrent or an archive. */
export function LinkFiles({ act, link }: PartProps) {
  // They can still be seen while they fold away.
  const shown = link.contents ?? link
  const { info, skip = [] } = shown
  return (
    <Shut className="add-files" open={listsFiles(link)}>
      {() =>
        info?.files && (
          <TorrentFiles
            files={info.files}
            skip={skip}
            note={noteOf(link)}
            onChange={(skip) => act.change(shown, { skip })}
          />
        )
      }
    </Shut>
  )
}

export function LookInside({ act, link }: PartProps) {
  if (!isArchive(link) || link.info!.files) return null
  return (
    <button type="button" className="add-look" disabled={link.looking} onClick={() => act.lookInside(link)}>
      {link.looking ? (
        <LoaderCircle size={14} className="spin" aria-hidden />
      ) : (
        <PackageOpen size={14} aria-hidden />
      )}
      {link.looking ? t('Looking inside') : t('Choose files inside')}
    </button>
  )
}

/** Changes between a .torrent file and what is in it. */
export function SwapTorrent({ act, link }: PartProps) {
  if (!link.info?.source && !link.contents) return null
  const Icon = link.contents ? Magnet : FileDown
  return (
    <button type="button" className="add-look" onClick={() => act.swapTorrent(link)}>
      <Icon size={14} aria-hidden />
      {link.contents ? t('Download what is in it') : t('Only the .torrent file')}
    </button>
  )
}
