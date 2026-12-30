import type { Download } from '../backend/types'
import { Connections } from './Connections'
import { TorrentDetails } from './TorrentDetails'

/** What a download shows when it is opened. */
export const Details = ({ download }: { download: Download }) =>
  download.torrent ? (
    <TorrentDetails download={download} torrent={download.torrent} />
  ) : (
    <Connections download={download} />
  )
