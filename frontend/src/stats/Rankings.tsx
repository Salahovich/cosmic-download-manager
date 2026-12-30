import type { ReactNode } from 'react'
import type { FileRecord } from '../backend/types'
import { FileIcon } from '../icons/FileIcon'
import { formatBytes, formatWhen } from '../lib/format'

export function RecordRow(props: { name: string; file?: FileRecord; value: (file: FileRecord) => string }) {
  const { name, file, value } = props
  if (!file) return null
  return (
    <li>
      <FileIcon name={file.name} kind={file.kind} size={26} />
      <span className="record-name">{name}</span>
      <span className="record-file">{file.name}</span>
      <strong>{value(file)}</strong>
      <span className="record-when">{formatWhen(file.finishedAt)}</span>
    </li>
  )
}

interface RankingEntry {
  name: string
  icon: ReactNode
  files: number
  bytes: number
}

const SHOWN = 6

export function Ranking({ entries }: { entries: RankingEntry[] }) {
  const most = Math.max(...entries.map((entry) => entry.files))
  const rest = entries.slice(SHOWN)
  return (
    <>
      <ul className="ranking">
        {entries.slice(0, SHOWN).map(({ name, icon, files, bytes }) => (
          <li key={name}>
            {icon}
            <span className="ranking-name">{name}</span>
            <span className="ranking-size">{formatBytes(bytes)}</span>
            <span className="ranking-files">{files === 1 ? '1 file' : `${files} files`}</span>
            <span className="ranking-bar" style={{ width: `${(files / most) * 100}%` }} />
          </li>
        ))}
      </ul>
      {rest.length > 0 && (
        <p className="note">
          {rest.length} more with {rest.reduce((total, entry) => total + entry.files, 0)} files.
        </p>
      )}
    </>
  )
}
