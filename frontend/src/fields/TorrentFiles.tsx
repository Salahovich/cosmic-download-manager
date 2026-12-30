import { memo, useCallback, useRef } from 'react'
import type { TorrentFile } from '../backend/types'
import { Checkbox } from '../ui/Checkbox'
import { FileIcon } from '../icons/FileIcon'
import { formatBytes } from '../lib/format'
import { kindOf } from '../lib/links'
import { chosenFiles } from '../lib/chosen'
import { t } from '../lib/lang'

interface Props {
  files: TorrentFile[]
  /** The numbers of the files that are not wanted. */
  skip: number[]
  /** Left out when there is nothing to choose any more. */
  onChange?: (skip: number[]) => void
  /** What happens with the chosen ones. */
  note?: string
  /** Shows how much of each file is there. */
  progress?: boolean
}

/** The files of a torrent or in an archive, to choose the ones to download. */
export function TorrentFiles({ files, skip, onChange, note, progress = false }: Props) {
  const last = useRef<number>(undefined)
  const now = useRef({ files, skip, onChange })
  now.current = { files, skip, onChange }
  const chosen = chosenFiles(files, skip)
  const skipped = new Set(skip)

  /** With range, does the same to everything between the last box and this one. */
  const choose = useCallback((index: number, range: boolean) => {
    const { files, skip, onChange } = now.current
    const all = files.map((file) => file.index)
    const from = range && last.current !== undefined ? all.indexOf(last.current) : -1
    const to = all.indexOf(index)
    last.current = index
    const same = new Set(from < 0 ? [index] : all.slice(Math.min(from, to), Math.max(from, to) + 1))
    const rest = skip.filter((one) => !same.has(one))
    onChange?.(skip.includes(index) ? rest : [...rest, ...same])
  }, [])

  return (
    <div className="torrent-files">
      <div className="torrent-pick">
        {onChange && (
          <Checkbox
            label={t('Select all files')}
            checked={chosen.length === files.length}
            mixed={chosen.length > 0 && chosen.length < files.length}
            onChange={() => onChange(chosen.length < files.length ? [] : files.map(({ index }) => index))}
          />
        )}
        <span>
          {chosen.length === files.length
            ? t('{0} files', files.length)
            : t('{0} of {1} files', chosen.length, files.length)}
        </span>
        {note && <span className="torrent-note">{note}</span>}
      </div>
      <ul>
        {files.map((file) => (
          <Line
            key={file.index}
            index={file.index}
            path={file.path}
            size={file.size}
            part={progress && file.size ? Math.floor((file.received / file.size) * 100) : undefined}
            wanted={!skipped.has(file.index)}
            onChoose={onChange && choose}
          />
        ))}
      </ul>
    </div>
  )
}

interface LineProps {
  index: number
  path: string
  size: number
  /** In percent. */
  part?: number
  wanted: boolean
  onChoose?: (index: number, range: boolean) => void
}

const Line = memo(function Line({ index, path, size, part, wanted, onChoose }: LineProps) {
  const cut = path.lastIndexOf('/') + 1
  const name = path.slice(cut)
  return (
    <li data-off={!wanted || undefined}>
      {onChoose && (
        <Checkbox
          label={t('Download {0}', name)}
          checked={wanted}
          onChange={(range) => onChoose(index, range)}
        />
      )}
      <FileIcon name={name} kind={kindOf(name)} size={22} />
      <span className="torrent-file" title={path} onClick={(event) => onChoose?.(index, event.shiftKey)}>
        {name}
        {cut > 0 && <small>{path.slice(0, cut - 1)}</small>}
      </span>
      {part !== undefined && <span>{wanted ? `${part}%` : t('Left out')}</span>}
      <span>{formatBytes(size)}</span>
    </li>
  )
})
