import type { LinkInfo, Quality, QualityId } from '../backend/types'
import { t } from './lang'

/** For videos that were not asked yet which qualities they have. */
export const COMMON: Quality[] = ['best', '2160', '1440', '1080', '720', '480', '360', 'audio'].map((id) => ({
  id,
}))

export function qualityName(id: QualityId): string {
  if (id === 'best') return t('Best quality')
  if (id === 'audio') return t('Sound only')
  if (id === '4320') return '8K'
  if (id === '2160') return '4K'
  return `${id}p`
}

/** For the row to choose from. */
export const shortQualityName = (id: QualityId): string =>
  id === 'best' ? t('Best') : id === 'audio' ? t('Sound') : qualityName(id)

const linesOf = (id: QualityId): number => (id === 'best' ? Infinity : id === 'audio' ? 0 : Number(id))

/** What the engine will take: the best that is not more than wanted, or else the smallest. */
export function fitQuality(qualities: Quality[] | undefined, wanted: QualityId): QualityId {
  if (!qualities?.length || qualities.some(({ id }) => id === wanted)) return wanted
  const pictures = qualities.map(({ id }) => id).filter((id) => id !== 'audio')
  if (wanted === 'audio' || pictures.length === 0) return pictures.length ? pictures.at(-1)! : 'audio'
  const sorted = pictures.toSorted((a, b) => linesOf(b) - linesOf(a))
  return sorted.find((id) => linesOf(id) <= linesOf(wanted)) ?? sorted.at(-1)!
}

/** Every quality that at least one of the videos has, best first. */
export function qualitiesOf(videos: LinkInfo[]): Quality[] {
  if (videos.some((video) => !video.qualities)) return COMMON
  const ids = new Set(videos.flatMap((video) => video.qualities!.map(({ id }) => id)))
  return [...ids].toSorted((a, b) => linesOf(b) - linesOf(a)).map((id) => ({ id }))
}
