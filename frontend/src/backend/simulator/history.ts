import { kindOf } from '../../lib/links'
import { startOfHour } from '../stats'
import type { FileRecord, HourRecord } from '../types'

// A made-up past for the statistics page, the same on every start.

const MB = 1024 * 1024
const DAYS = 180

// Link, file names, and the usual size in MB. Repeated lines are downloaded more often.
const SOURCES: [url: string, names: string[], size: number][] = [
  [
    'https://www.youtube.com/watch',
    ['Deep field documentary.mp4', 'Telescope setup guide.mp4', 'Live launch.mp4'],
    620,
  ],
  ['https://www.youtube.com/watch', ['Lecture on pulsars.mp4', 'Concert recording.mp4'], 900],
  ['https://github.com/releases', ['toolkit-windows-x64.zip', 'editor-setup.exe', 'compiler.msi'], 95],
  ['https://drive.google.com/file', ['Course notes.pdf', 'Project files.zip', 'Interview.mp4'], 240],
  ['https://www.instagram.com/reel', ['Reel.mp4', 'Story.mp4'], 34],
  ['https://x.com/status', ['Clip.mp4', 'Thread video.mp4'], 22],
  ['https://soundcloud.com/set', ['Late set.mp3', 'Morning mix.mp3'], 110],
  ['https://releases.ubuntu.com', ['ubuntu-server-amd64.iso'], 2900],
  ['https://store.steampowered.com', ['Game soundtrack.flac', 'Mod pack.7z'], 1400],
  ['https://www.reddit.com/r/space', ['Andromeda.png', 'Moon mosaic.jpg'], 14],
  ['https://huggingface.co/models', ['weights.bin'], 4200],
  ['https://data.example.org', ['measurements.csv', 'report.pdf'], 18],
]

/** A small seeded random generator (mulberry32). */
function seeded(seed: number): () => number {
  let state = seed
  return () => {
    state = (state + 0x6d2b79f5) | 0
    let mixed = Math.imul(state ^ (state >>> 15), 1 | state)
    mixed = (mixed + Math.imul(mixed ^ (mixed >>> 7), 61 | mixed)) ^ mixed
    return ((mixed ^ (mixed >>> 14)) >>> 0) / 4_294_967_296
  }
}

export function sampleHistory(now: number): { files: FileRecord[]; hours: HourRecord[] } {
  const random = seeded(12)
  const files: FileRecord[] = []
  const hours: HourRecord[] = []
  for (let day = DAYS; day >= 1; day--) {
    const date = new Date(now)
    date.setDate(date.getDate() - day)
    const weekend = date.getDay() % 6 === 0
    // The line got faster a while ago, and some days are simply bad.
    const line = (day > 40 ? 24 : 33) * (random() < 0.08 ? 0.45 : 0.85 + random() * 0.3) * MB
    const clocks = Array.from({ length: Math.floor(random() * (weekend ? 6 : 4)) }, () =>
      Math.floor(random() < 0.12 ? random() * 8 : 8 + random() * 16),
    )
    for (const clock of [...new Set(clocks)].toSorted((a, b) => a - b)) {
      // Evenings are busy, for the neighbours too.
      const speed = line * (clock >= 19 && clock <= 22 ? 0.58 : clock < 8 ? 1.12 : 0.9 + random() * 0.15)
      const at = startOfHour(date.setHours(clock))
      const [url, names, usual] = SOURCES[Math.floor(random() * SOURCES.length)]!
      const name = names[Math.floor(random() * names.length)]!
      const size = Math.round(usual * (0.4 + random() * 1.5) * MB)
      const seconds = size / speed
      const peakSpeed = speed * (1.15 + random() * 0.35)
      files.push({ name, url, kind: kindOf(name), size, seconds, peakSpeed, finishedAt: at + seconds * 1000 })
      hours.push({ at, bytes: size, seconds, peakSpeed })
    }
  }
  return { files, hours }
}
