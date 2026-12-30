import { neededFor } from '../../lib/chosen'
import { kindOf, nameFromLink } from '../../lib/links'
import type { Download, Torrent } from '../types'
import { GB, MB, nextId } from './chance'
import { FOLDER } from './defaults'
import { judge } from './security'
import { magnet, NIGHT_SKY, torrentOf } from './torrents'
import { split, sum } from './transfer'

function sample(
  url: string,
  minutesAgo: number,
  rest: Partial<Download> & { progress?: number; split?: number },
): Download {
  const { progress = 0, split: count = 0, ...own } = rest
  const name = own.name ?? nameFromLink(url)
  const parts = count && own.size ? split(own.size, count, progress) : []
  const received = own.received ?? sum(parts, 'received')
  // The speed it had before the preview was opened.
  const usual = Math.min(own.speedLimit || Infinity, parts.length ? 18 * MB : 3 * MB) * 0.9
  return {
    id: nextId(),
    url,
    name,
    kind: kindOf(name),
    folder: FOLDER,
    status: 'queued',
    received,
    speed: 0,
    parts,
    connections: 0,
    speedLimit: null,
    seconds: received / usual,
    peakSpeed: received ? usual * 1.1 : 0,
    resumable: true,
    addedAt: Date.now() - minutesAgo * 60_000,
    ...own,
  }
}

export function samples(): Download[] {
  const done = (url: string, minutesAgo: number, size: number, speed: number, name?: string): Download =>
    sample(url, minutesAgo, {
      ...(name && { name }),
      size,
      received: size,
      status: 'finished',
      seconds: size / (speed * MB),
      peakSpeed: speed * 1.6 * MB,
      security: judge(name ?? nameFromLink(url)),
      finishedAt: Date.now() - minutesAgo * 60_000 + (size / (speed * MB)) * 1000,
    })
  return [
    sample('https://releases.ubuntu.com/26.04/ubuntu-26.04-desktop-amd64.iso', 30, {
      size: 6.1 * GB,
      status: 'active',
      split: 8,
      progress: 0.38,
    }),
    sample('https://www.youtube.com/watch?v=aurora-4k', 28, {
      name: 'Aurora over Tromsø 4K.mp4',
      quality: '2160',
      size: 1.3 * GB,
      status: 'active',
      split: 4,
      progress: 0.3,
      speedLimit: 6 * MB,
    }),
    sample('https://reports.example.com/export?format=csv', 27, {
      name: 'orders-2026.csv',
      status: 'active',
      received: 18 * MB,
      resumable: false,
    }),
    sample('https://drive.google.com/file/d/lecture-12', 9, {
      name: 'lecture-12-stellar-spectra.mp4',
      size: 1.8 * GB,
      status: 'paused',
      split: 6,
      progress: 0.62,
    }),
    sample('https://archive.org/download/sky-survey/plates-1998.tar.zst', 1, {
      size: 14.2 * GB,
      agent: 'Claude Code',
    }),
    sample('https://mirror.example.net/maps/europe-latest.zip', 26, {
      size: 3.4 * GB,
      status: 'failed',
      split: 6,
      progress: 0.71,
      failure: {
        message: 'The connection to mirror.example.net broke 5 times in a row.',
        advice: 'Try again to continue from where it stopped.',
      },
    }),
    sample('https://www.dropbox.com/s/contract/site-photos.zip', 190, {
      size: 640 * MB,
      status: 'failed',
      failure: {
        message: 'www.dropbox.com says this link has expired or needs a login (403).',
        advice: 'Get a new link, then choose Edit and paste it in.',
      },
    }),
    done('https://www.instagram.com/reel/observatory', 34, 48 * MB, 9, 'Observatory reel.mp4'),
    done('https://x.com/nasa/status/rover-landing', 48, 26 * MB, 12, 'Rover landing.mp4'),
    done('https://music.example.com/albums/night-drive.flac', 95, 312 * MB, 21, 'Night Drive.flac'),
    done('https://www.facebook.com/events/meteor-shower', 160, 84 * MB, 14, 'Meteor shower live.mp4'),
    done('https://github.com/git-for-windows/git/releases/download/Git-64-bit.exe', 1500, 68 * MB, 30),
    done('https://ftp.example.org/papers/redshift-survey-2026.pdf', 1720, 8.4 * MB, 8),
    done('https://www.reddit.com/r/space/comments/nebula', 2900, 11 * MB, 10, 'Orion nebula.png'),
    done('https://wetransfer.com/downloads/iceland', 4400, 2.2 * GB, 17, 'Iceland 2026.zip'),
  ]
}

/** Torrents in each state: open the preview with ?torrents. */
export function torrentSamples(): Download[] {
  const skip = [10, 12]
  const size = neededFor(NIGHT_SKY, skip)
  const entry = (
    letter: string,
    name: string,
    torrent: Partial<Torrent>,
    rest: Partial<Download>,
  ): Download =>
    sample(magnet(letter, name), 12, {
      name,
      size,
      kind: 'video',
      torrent: torrentOf(letter.repeat(40), NIGHT_SKY, torrent),
      ...rest,
    })
  return [
    entry(
      'a',
      'Night Sky, season 1',
      { skip, uploaded: 210 * MB },
      { status: 'active', received: size * 0.31 },
    ),
    entry(
      'b',
      'Torrent bbbbbbbb',
      { files: 0, many: false, kind: 'other' },
      { status: 'active', size: undefined, step: 'looking' },
    ),
    entry(
      'c',
      'Deep field images',
      { kind: 'image' },
      { kind: 'image', status: 'paused', received: size * 0.7 },
    ),
    entry(
      'd',
      'Open music 2026',
      { kind: 'audio', sharing: true, uploaded: 800 * MB, goal: size },
      {
        kind: 'audio',
        status: 'finished',
        received: size,
        seconds: 400,
        peakSpeed: 20 * MB,
        finishedAt: Date.now() - 600_000,
      },
    ),
    ...samples(),
  ]
}

/** A file that is just complete, and one of each result of the security check: open the preview with ?security. */
export const securitySamples = (): Download[] => {
  const size = 48 * MB
  const entry = (name: string, rest: Partial<Download> = {}): Download =>
    sample(`https://files.example.org/${name}`, 6, {
      size,
      received: size,
      status: 'finished',
      seconds: 9,
      peakSpeed: 7 * MB,
      finishedAt: Date.now() - 300_000,
      security: judge(name),
      ...rest,
    })
  return [
    sample('https://files.example.org/virus-tool.zip', 1, {
      size,
      status: 'active',
      split: 4,
      progress: 0.7,
    }),
    entry('film-music.flac'),
    entry('editor-setup.exe'),
    entry('virus-invoice.pdf'),
    ...samples(),
  ]
}

/** A long list, to see how the interface copes: open the preview with ?downloads=5000. */
export const manySamples = (count: number): Download[] => [
  ...samples(),
  ...Array.from({ length: count }, (_, index) =>
    sample(
      `https://files${index % 40}.example.org/${index}.${['zip', 'mp4', 'pdf', 'png'][index % 4]}`,
      5000 + index,
      {
        name: `Old file ${index + 1}.${['zip', 'mp4', 'pdf', 'png'][index % 4]}`,
        size: (1 + (index % 900)) * MB,
        received: (1 + (index % 900)) * MB,
        status: 'finished',
        seconds: 10,
        peakSpeed: 20 * MB,
        finishedAt: Date.now() - (5000 + index) * 60_000,
      },
    ),
  ),
]
