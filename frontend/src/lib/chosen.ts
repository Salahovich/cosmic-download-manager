import type { TorrentFile } from '../backend/types'

export function chosenFiles(files: TorrentFile[], skip: number[] = []): TorrentFile[] {
  const skipped = new Set(skip)
  return files.filter(({ index }) => !skipped.has(index))
}

/** How much has to be downloaded for the chosen files. Those in the same block come together. */
export function neededFor(files: TorrentFile[], skip: number[] = []): number {
  const blocks = new Map<number, number>()
  let needed = 0
  for (const { size, packed = size, block } of chosenFiles(files, skip)) {
    if (block) blocks.set(block, Math.max(blocks.get(block) ?? 0, packed))
    else needed += packed
  }
  return [...blocks.values()].reduce((sum, packed) => sum + packed, needed)
}

/** Whether files that nobody wants have to come too, because the chosen ones cannot be unpacked without them. */
export function bringsOthers(files: TorrentFile[], skip: number[] = []): boolean {
  const skipped = new Set(skip)
  const reach = new Map<number, number>()
  for (const { block, packed = 0 } of chosenFiles(files, skip)) {
    if (block) reach.set(block, Math.max(reach.get(block) ?? 0, packed))
  }
  return files.some(
    ({ index, size, block, packed = 0 }) =>
      size > 0 && block && skipped.has(index) && packed <= (reach.get(block) ?? 0),
  )
}
