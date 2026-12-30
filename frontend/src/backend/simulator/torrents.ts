import type { Download, Swarm, Torrent, TorrentFile } from '../types'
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

/** The files and the people of a torrent, at this moment. */
export function swarmOf({ size = 1, received, status, torrent }: Download): Swarm {
  if (!torrent?.files) return { files: [], peers: [] }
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
  return { files, peers }
}
