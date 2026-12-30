import { Grid3x3, type LucideIcon, Rows3 } from 'lucide-react'
import { useContext, useRef } from 'react'
import type { Download, Part, PartsView } from '../backend/types'
import { blocksOf, partAt } from '../lib/blocks'
import { formatBytes, formatSpeed } from '../lib/format'
import { isDone, mergeDone, scaleOf, shiftColor, shiftOf } from '../lib/shift'
import { ViewSwitch } from '../ui/ViewSwitch'
import { Blocks, ROWS, useColumns } from './Blocks'
import { ConnectionList, SpeedScale } from './ConnectionList'
import { PartsViewControl } from './partsView'
import { blockAt, PartTip, usePointer } from './pointing'
import { Strip } from './Strip'
import { t } from '../lib/lang'

const VIEWS: Record<PartsView, { name: string; icon: LucideIcon }> = {
  blocks: { name: t('Blocks'), icon: Grid3x3 },
  line: { name: t('Line and list'), icon: Rows3 },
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
  const { place, handlers } = usePointer(picture)

  const active = status === 'active'
  const scale = scaleOf(download.parts)
  const parts = mergeDone(download.parts)
  const colorOf = (part: Part): string | undefined =>
    active && !isDone(part) ? shiftColor(shiftOf(part.speed, scale)) : undefined
  // The parts change while the pointer rests, so its place in the file counts. In a block that is the middle, as for its colour.
  const at = place && (view === 'blocks' ? (blockAt(place, columns) + 0.5) / (columns * ROWS) : place.x)
  const lit = at !== undefined && size ? partAt(parts, at * size) : undefined
  const [title, detail] = tell(lit, busy.findIndex(({ id }) => id === lit?.id) + 1, active)

  return (
    <div className="parts">
      {size ? (
        <div className="parts-head">
          <span>
            {view === 'blocks'
              ? columns > 0 && t('Each block is {0} of the file', formatBytes(size / (columns * ROWS)))
              : t('The file from its beginning to its end')}
          </span>
          <ViewSwitch label={t('View of the parts')} views={VIEWS} value={view} onChange={control.choose} />
        </div>
      ) : null}
      <div
        ref={picture}
        className="parts-picture"
        role="img"
        aria-label={t('The parts of the file that each connection has fetched')}
        data-view={view}
        data-status={status}
        data-pointed={lit !== undefined || undefined}
        {...handlers}
      >
        {view === 'line' ? (
          <Strip parts={parts} size={size} lit={lit} colorOf={colorOf} />
        ) : (
          columns > 0 && (
            <Blocks
              squares={blocksOf(parts, size!, columns * ROWS).map(({ part, filled }) => ({
                filled,
                color: part && colorOf(part),
                lit: lit !== undefined && part?.id === lit.id,
              }))}
            />
          )
        )}
        {place && size ? (
          <PartTip place={place} above={view === 'blocks'} title={title} lines={[detail]} />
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

/** What a stretch has to say. The number of its connection is 0 when none works on it. */
function tell(part: Part | undefined, connection: number, active: boolean): [string, string] {
  if (!part) return [t('Not started'), t('No connection was here yet')]
  if (isDone(part)) return [t('Complete'), t('{0} of the file', formatBytes(part.length))]
  const left = t('{0} left', formatBytes(part.length - part.received))
  if (!active) return [left, t('{0} of this part is there', formatBytes(part.received))]
  if (!connection) return [t('Waiting for a connection'), left]
  return [part.speed ? formatSpeed(part.speed) : t('Connecting'), t('Connection {0}, {1}', connection, left)]
}
