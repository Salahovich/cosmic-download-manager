import type { Download, Swarm, Torrent, TorrentBlock, TorrentFile } from '../types'
import { KB, MB, random } from './chance'

export const magnet = (letter: string, name: string): string =>
  `magnet:?xt=urn:btih:${letter.repeat(40)}&dn=${encodeURIComponent(name)}`

const filesOf = (...files: [path: string, size: number][]): TorrentFile[] =>
  files.map(([path, size], index) => ({ index, path, size, received: 0 }))

/** What every magnet link leads to here. */
export const NIGHT_SKY = filesOf(
  ...Array.from({ length: 9 }, (_, at): [string, number] => [
    `Episodes/Night Sky ${at + 1}.mkv`,
    (420 + at * 37) * MB,
  ]),
  ['Soundtrack/Night Sky.flac', 310 * MB],
  ['Subtitles/English.srt', 96 * KB],
  ['Cover.jpg', 3.1 * MB],
  ['Read me.txt', 2 * KB],
)

const PEOPLE = ['qBittorrent 5.1', 'Transmission 4.0', 'libtorrent 2.0', 'Deluge 2.2', 'μTorrent 3.6', '']

export const torrentOf = (hash: string, files: TorrentFile[], more: Partial<Torrent> = {}): Torrent => ({
  hash,
  files: files.length,
  skip: [],
  many: files.length > 1,
  kind: 'video',
  uploaded: 0,
  sharing: false,
  goal: 0,
  peers: 0,
  seeds: 0,
  uploadSpeed: 0,
  ...more,
})

/** The files, the people and the blocks of a torrent, at this moment. */
export function swarmOf({ size = 1, received, status, torrent }: Download, count: number): Swarm {
  if (!torrent?.files) return { files: [], peers: [], blocks: [] }
  const files = NIGHT_SKY.map((file) => {
    // Some files are further than others.
    const part = status === 'finished' ? 1 : Math.min(1, (received / size) * (0.6 + (file.index % 5) * 0.2))
    return { ...file, received: torrent.skip.includes(file.index) ? 0 : Math.floor(file.size * part) }
  })
  const downloading = status === 'active'
  const peers = Array.from({ length: torrent.peers }, (_, at) => ({
    address: `203.0.113.${at + 10}:51413`,
    program: PEOPLE[at % PEOPLE.length]!,
    has: at < torrent.seeds ? 1 : ((at * 37) % 100) / 100,
    down: downloading && at % 3 !== 2 ? random(0.2, 1.6) * MB : 0,
    up: at >= torrent.seeds && at % 2 ? random(20, 300) * KB : 0,
  }))
  const blocks = status === 'finished' ? [] : blocksOf(files, torrent, count, downloading)
  return { files, peers, blocks }
}

/** Always the same number for the same block, from 0 to 1. */
const turnOf = (block: number): number => (Math.abs(Math.sin((block + 1) * 12.9898)) * 43758.5453) % 1

/** The pieces come in no order, because the rarest ones are asked for first. */
function blocksOf(
  files: TorrentFile[],
  { skip, peers, seeds }: Torrent,
  count: number,
  downloading: boolean,
): TorrentBlock[] {
  const length = files.reduce((total, { size }) => total + size, 0) / count
  let at = 0
  let end = files[0]!.size
  return Array.from({ length: count }, (_, block) => {
    while ((block + 0.5) * length > end && at < files.length - 1) end += files[++at]!.size
    const { index, received, size } = files[at]!
    if (skip.includes(index)) return { file: index, wanted: false, filled: 0, arriving: false }
    const ahead = received / size - turnOf(block)
    if (ahead >= 0) return { file: index, wanted: true, filled: 1, arriving: false }
    const arriving = downloading && peers > 0 && ahead > -0.05
    // Without somebody who has everything, a few pieces can be missing everywhere.
    const people = seeds + Math.floor(turnOf(block + count) * (peers - seeds + 1))
    return {
      file: index,
      wanted: true,
      filled: arriving ? 1 + ahead * 20 : 0,
      arriving,
      people: downloading && peers > 0 ? people : undefined,
    }
  })
}
