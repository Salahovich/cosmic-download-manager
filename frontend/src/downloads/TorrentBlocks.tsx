import type { RefObject } from 'react'
import type { Download, Swarm, TorrentBlock } from '../backend/types'
import { formatBytes } from '../lib/format'
import { Blocks, columnsOf, type Square } from './Blocks'
import { blockAt, PartTip, usePointer } from './pointing'

const ARRIVING = 'var(--shift-fast)'

interface Props {
  download: Download
  swarm?: Swarm
  /** What the blocks are drawn in. Its width decides how many there are. */
  picture: RefObject<HTMLDivElement | null>
}

/**
 * How far each slice of a torrent is. Its pieces come in no order and from many
 * people at once, so there is no speed to show. What counts is what is there
 * and who has the rest. The file under the pointer is lit.
 */
export function TorrentBlocks({ download, swarm, picture }: Props) {
  const { place, handlers } = usePointer(picture)
  const blocks = swarm?.blocks ?? []
  const files = swarm?.files ?? []
  const total = files.reduce((sum, { size }) => sum + size, 0)
  const pointed = place && blocks[blockAt(place, columnsOf(blocks.length))]
  const states = new Set(blocks.map(stateOf))

  return (
    <div className="parts">
      <div className="parts-head">
        <span>
          {blocks.length > 0 && `Each block is ${formatBytes(total / blocks.length)} of the torrent`}
        </span>
        <ul className="parts-legend">
          {LEGEND.filter(({ state }) => states.has(state)).map(({ state, name }) => (
            <li key={state} data-state={state}>
              <i />
              {name}
            </li>
          ))}
        </ul>
      </div>
      <div
        ref={picture}
        className="parts-picture"
        role="img"
        aria-label="How far each part of the torrent is"
        data-view="blocks"
        data-status={download.status}
        data-pointed={(files.length > 1 && pointed && pointed.file >= 0) || undefined}
        {...handlers}
      >
        {blocks.length > 0 && (
          <Blocks squares={blocks.map((block) => squareOf(block, block.file === pointed?.file))} />
        )}
        {place && pointed && (
          <PartTip
            place={place}
            above
            title={tell(pointed)}
            lines={[
              ...(files.length > 1 ? [nameOf(swarm!, pointed.file)] : []),
              ...(pointed.wanted && pointed.people ? [`${count(pointed.people)} the rest of it`] : []),
            ]}
          />
        )}
      </div>
    </div>
  )
}

type State = 'complete' | 'arriving' | 'missing' | 'nobody' | 'skipped'

/** What is missing has the colour of an empty bar, which needs no name. */
const LEGEND: { state: State; name: string }[] = [
  { state: 'complete', name: 'Complete' },
  { state: 'arriving', name: 'Arriving' },
  { state: 'nobody', name: 'Nobody has it now' },
  { state: 'skipped', name: 'Not wanted' },
]

function stateOf({ wanted, filled, arriving, people }: TorrentBlock): State {
  if (!wanted) return 'skipped'
  if (filled >= 1) return 'complete'
  if (people === 0) return 'nobody'
  return arriving ? 'arriving' : 'missing'
}

function squareOf(block: TorrentBlock, lit: boolean): Square {
  const state = stateOf(block)
  return {
    // In steps that can be seen, so that the others need not be drawn again.
    filled: Math.floor(block.filled * 20 + 1e-6) / 20,
    color: block.arriving ? ARRIVING : undefined,
    lit,
    state: state === 'skipped' || state === 'nobody' ? state : undefined,
  }
}

function tell(block: TorrentBlock): string {
  const percent = `${Math.floor(block.filled * 100)}%`
  switch (stateOf(block)) {
    case 'complete':
      return 'Complete'
    case 'skipped':
      return 'Not wanted'
    case 'nobody':
      return block.filled ? `${percent} is there, nobody has the rest now` : 'Nobody has it now'
    case 'arriving':
      return `Arriving, ${percent}`
    case 'missing':
      return block.filled ? `${percent} is there` : 'Not here yet'
  }
}

const count = (people: number): string => (people === 1 ? '1 person has' : `${people} people have`)

const nameOf = ({ files }: Swarm, index: number): string =>
  files
    .find((file) => file.index === index)
    ?.path.split('/')
    .at(-1) ?? 'Between two files'
