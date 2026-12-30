import { kindOf } from '../../lib/links'
import type { LinkInfo, Quality } from '../types'
import { KB, random } from './chance'

export const VIDEO_SITES = new Set(
  'youtube x instagram facebook tiktok vimeo dailymotion twitch reddit pinterest'.split(' '),
)

const ROWS = [4320, 2160, 1440, 1080, 720, 480, 360, 240, 144]
export const isFile = (name: string): boolean => kindOf(name) !== 'other'

export function videoInfo(url: string, name: string): LinkInfo {
  const seconds = Math.round(random(40, 1500))
  const qualities: Quality[] = ROWS.map((rows) => ({
    id: String(rows),
    size: Math.round(seconds * rows * 420),
  }))
  qualities.push({ id: 'audio', size: seconds * 16 * KB })
  return { url, name, kind: 'video', resumable: true, video: true, seconds, qualities }
}
