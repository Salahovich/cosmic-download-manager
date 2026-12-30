import { averageSpeed } from '../../lib/shift'
import type { Download, Part, Settings, Torrent } from '../types'
import { GB, KB, MB, random } from './chance'

const SMALLEST_SPLIT = 4 * MB

export function split(size: number, count: number, progress = 0): Part[] {
  const length = Math.ceil(size / count)
  return Array.from({ length: count }, (_, id) => {
    const start = id * length
    const own = Math.min(length, size - start)
    return {
      id,
      start,
      length: own,
      received: Math.floor(own * Math.min(1, progress * random(0.7, 1.3))),
      speed: 0,
    }
  })
}

export const sum = (parts: Part[], key: 'received' | 'speed'): number =>
  parts.reduce((total, part) => total + part[key], 0)

export const stopped = (download: Download): Download => ({
  ...download,
  speed: 0,
  parts: download.parts.map((part) => ({ ...part, speed: 0 })),
  ...(download.torrent && { torrent: { ...download.torrent, uploadSpeed: 0, peers: 0, seeds: 0 } }),
})

/** A finished torrent gives to others until it has given enough. */
export function give(download: Download, seconds: number): Download {
  const torrent = download.torrent!
  const uploadSpeed = wander(torrent.uploadSpeed, 700 * KB)
  const uploaded = torrent.uploaded + uploadSpeed * seconds
  const enough = torrent.goal > 0 && uploaded >= torrent.goal
  return {
    ...download,
    torrent: enough
      ? { ...torrent, uploaded, sharing: false, uploadSpeed: 0, peers: 0, seeds: 0 }
      : { ...torrent, uploaded, uploadSpeed, peers: 5, seeds: 0 },
  }
}

export function begin(download: Download, settings: Settings): Download {
  if (download.torrent) return { ...download, status: 'active' }
  if (!download.resumable) return { ...download, status: 'active' }
  const size = download.size ?? Math.round(random(60 * MB, 2 * GB))
  const count = download.connections || settings.connections || (size > GB ? 8 : 4)
  const parts = download.parts.length ? download.parts : split(size, count)
  return { ...download, size, parts, status: 'active' }
}

export function advance(download: Download, seconds: number, limit: number): Download {
  const next = move(download, seconds, limit)
  return {
    ...next,
    seconds: download.seconds + seconds,
    peakSpeed: Math.max(download.peakSpeed, next.speed),
  }
}

function moveTorrent(download: Download, torrent: Torrent, seconds: number, limit: number): Download {
  if (!download.size) return download
  const speed = Math.min(limit, wander(download.speed, 6 * MB))
  const received = Math.min(download.size, download.received + speed * seconds)
  const uploadSpeed = wander(torrent.uploadSpeed, 400 * KB)
  const now = {
    ...torrent,
    uploadSpeed,
    uploaded: torrent.uploaded + uploadSpeed * seconds,
    peers: 14,
    seeds: 6,
  }
  if (received < download.size) return { ...download, received, speed, torrent: now }
  return {
    ...download,
    status: 'finished',
    received,
    speed: 0,
    finishedAt: Date.now(),
    torrent: { ...now, sharing: true, goal: received },
  }
}

function move(download: Download, seconds: number, limit: number): Download {
  if (download.torrent) return moveTorrent(download, download.torrent, seconds, limit)
  if (!download.size) {
    const speed = Math.min(limit, wander(download.speed, 2.5 * MB))
    return { ...download, speed, received: download.received + speed * seconds }
  }

  const wanted = download.parts.map((part) =>
    part.received < part.length ? wander(part.speed, 3.2 * MB) : 0,
  )
  const scale = Math.min(
    1,
    limit /
      Math.max(
        1,
        wanted.reduce((total, speed) => total + speed, 0),
      ),
  )
  const parts = download.parts.map((part, index): Part => {
    if (part.received >= part.length) return part.speed ? { ...part, speed: 0 } : part
    const speed = wanted[index]! * scale
    return { ...part, speed, received: Math.min(part.length, part.received + speed * seconds) }
  })
  const freed = parts.filter(
    (part, index) => part.received >= part.length && download.parts[index]!.received < part.length,
  ).length
  for (let index = 0; index < freed; index++) takeOver(parts)

  const received = sum(parts, 'received')
  if (received >= download.size) {
    return {
      ...download,
      status: 'finished',
      received: download.size,
      speed: 0,
      parts: [],
      finishedAt: Date.now(),
    }
  }
  return { ...download, parts, received, speed: sum(parts, 'speed') }
}

/** Gives a free connection the second half of the stretch that would finish last. */
function takeOver(parts: Part[]): void {
  const left = (part: Part): number => part.length - part.received
  const average = averageSpeed(parts) || 1
  const wait = (part: Part): number => left(part) / (part.speed || average)
  const index = parts.reduce((best, part, at) => (wait(part) > wait(parts[best]!) ? at : best), 0)
  const slow = parts[index]!
  if (left(slow) < SMALLEST_SPLIT) return
  const taken = Math.floor(left(slow) / 2)
  parts[index] = { ...slow, length: slow.length - taken }
  parts.push({
    id: Math.max(...parts.map((part) => part.id)) + 1,
    start: slow.start + slow.length - taken,
    length: taken,
    received: 0,
    speed: 0,
  })
}

/** Drifts a speed the way a real connection does. */
function wander(speed: number, usual: number): number {
  if (speed === 0) return usual * random(0.3, 1.7)
  const pulled = speed + (usual - speed) * 0.02
  return Math.max(usual * 0.15, pulled * random(0.9, 1.11))
}
