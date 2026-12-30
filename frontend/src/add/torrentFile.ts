import { backend } from '../backend'
import type { BrowserLink } from '../backend/types'
import { t } from '../lib/lang'

/** Far more than a real .torrent file has. */
const LONGEST = 32 * 1024 * 1024

const isTorrentFile = (file: File): boolean => file.name.toLowerCase().endsWith('.torrent')

/** Reads .torrent files from the disk. Rejects when one of them is something else. */
export const readTorrents = (files: File[]): Promise<BrowserLink[]> =>
  Promise.all(
    files.map(async (file) => {
      if (!isTorrentFile(file) || file.size > LONGEST)
        throw new Error(t('{0} is not a .torrent file.', file.name))
      const info = await backend.readTorrent(new Uint8Array(await file.arrayBuffer()))
      return { url: info.url, name: '', info }
    }),
  )
