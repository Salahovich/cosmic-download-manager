import { Grid3x3, type LucideIcon, Rows3 } from 'lucide-react'
import { type PointerEvent, useContext, useRef, useState } from 'react'
import type { Download, Part, PartsView } from '../backend/types'
import { partAt } from '../lib/blocks'
import { formatBytes, formatSpeed } from '../lib/format'
import { isDone, mergeDone, scaleOf, shiftColor, shiftOf } from '../lib/shift'
import { ViewSwitch } from '../ui/ViewSwitch'
import { Blocks, ROWS, useColumns } from './Blocks'
import { ConnectionList, SpeedScale } from './ConnectionList'
import { PartsViewControl } from './partsView'
import { Strip } from './Strip'

const VIEWS: Record<PartsView, { name: string; icon: LucideIcon }> = {
  blocks: { name: 'Blocks', icon: Grid3x3 },
  line: { name: 'Line and list', icon: Rows3 },
}

interface Pointed {
  /** Where in the file, from 0 to 1. The parts change while the pointer rests, so it is not a part. */
  at: number
  /** Where in the picture, from 0 to 1. */
  x: number
  y: number
}

/**
 * The whole file and its parts, coloured by how the speed of each connection
 * compares with the others. What is under the pointer says how fast it is.
 */
export function Parts({ download, busy }: { download: Download; busy: Part[] }) {
  const { size, status } = download
  const control = useContext(PartsViewControl)
  // Without a size there is no whole to cut into blocks.
  const view = size ? control.view : 'line'
  const picture = useRef<HTMLDivElement>(null)
  const columns = useColumns(picture, view === 'blocks')
  const [pointed, setPointed] = useState<Pointed>()

  const active = status === 'active'
  const scale = scaleOf(download.parts)
  const parts = mergeDone(download.parts)
  const colorOf = (part: Part): string | undefined =>
    active && !isDone(part) ? shiftColor(shiftOf(part.speed, scale)) : undefined
  const lit = pointed && size ? partAt(parts, pointed.at * size) : undefined

  const point = ({ clientX, clientY }: PointerEvent): void => {
    const box = picture.current!.getBoundingClientRect()
    const x = within((clientX - box.x) / box.width)
    const y = within((clientY - box.y) / box.height)
    // The middle of a block decides, as for its colour.
    const block = Math.floor(y * ROWS) * columns + Math.floor(x * columns) + 0.5
    setPointed({ at: view === 'blocks' ? block / (columns * ROWS) : x, x, y })
  }

  return (
    <div className="parts">
      {size ? (
        <div className="parts-head">
          <span>
            {view === 'blocks'
              ? columns > 0 && `Each block is ${formatBytes(size / (columns * ROWS))} of the file`
              : 'The file from its beginning to its end'}
          </span>
          <ViewSwitch label="View of the parts" views={VIEWS} value={view} onChange={control.choose} />
        </div>
      ) : null}
      <div
        ref={picture}
        className="parts-picture"
        role="img"
        aria-label="The parts of the file that each connection has fetched"
        data-view={view}
        data-status={status}
        data-pointed={lit !== undefined || undefined}
        onPointerMove={point}
        onPointerLeave={() => setPointed(undefined)}
      >
        {view === 'line' ? (
          <Strip parts={parts} size={size} lit={lit} colorOf={colorOf} />
        ) : (
          columns > 0 && <Blocks parts={parts} size={size!} columns={columns} lit={lit} colorOf={colorOf} />
        )}
        {pointed && size ? (
          <PartTip
            pointed={pointed}
            above={view === 'blocks' && pointed.y >= 0.5}
            note={tell(lit, busy.findIndex(({ id }) => id === lit?.id) + 1, active)}
          />
        ) : null}
      </div>
      {active && busy.length > 1 && (
        <>
          {view === 'line' && <ConnectionList parts={busy} scale={scale} />}
          <SpeedScale scale={scale} />
        </>
      )}
    </div>
  )
}

const within = (place: number): number => Math.min(Math.max(place, 0), 0.9999)

interface TipProps {
  pointed: Pointed
  above: boolean
  note: [title: string, detail: string]
}

/** Stays inside the picture: on the side of the pointer with more room. */
function PartTip({ pointed: { x, y }, above, note: [title, detail] }: TipProps) {
  return (
    <div
      className="chart-tip part-tip"
      data-left={x > 0.5 || undefined}
      data-above={above || undefined}
      style={{ left: `${x * 100}%`, top: `${y * 100}%` }}
    >
      <strong>{title}</strong>
      <span>{detail}</span>
    </div>
  )
}

/** What a stretch has to say. The number of its connection is 0 when none works on it. */
function tell(part: Part | undefined, connection: number, active: boolean): [string, string] {
  if (!part) return ['Not started', 'No connection was here yet']
  if (isDone(part)) return ['Complete', `${formatBytes(part.length)} of the file`]
  const left = `${formatBytes(part.length - part.received)} left`
  if (!active) return [left, `${formatBytes(part.received)} of this part is there`]
  if (!connection) return ['Waiting for a connection', left]
  return [part.speed ? formatSpeed(part.speed) : 'Connecting', `Connection ${connection}, ${left}`]
}
