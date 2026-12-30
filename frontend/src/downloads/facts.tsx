import type { Download } from '../backend/types'
import { averageOf, folderName, formatDuration, formatLimit, formatSpeed } from '../lib/format'

/** One number of the figures in the details. */
export const Figure = ({ name, value }: { name: string; value: string }) => (
  <div>
    <dt>{name}</dt>
    <dd>{value}</dd>
  </div>
)

/** The speed shown is smoothed, so in the first seconds it can stay below the average. */
const bestOf = (download: Download): number => Math.max(download.peakSpeed, averageOf(download))

/** The figures that every kind of download has while it is on its way. */
export function SpeedFigures({ download }: { download: Download }) {
  const average = averageOf(download)
  const best = bestOf(download)
  return (
    <>
      <Figure name="Average speed" value={average ? formatSpeed(average) : '–'} />
      <Figure name="Best speed" value={best ? formatSpeed(best) : '–'} />
      <Figure name="Time so far" value={download.seconds >= 1 ? formatDuration(download.seconds) : '–'} />
    </>
  )
}

/** The facts that every kind of download has. */
export function CommonFacts({ download }: { download: Download }) {
  const best = bestOf(download)
  return (
    <>
      <dt>Saved in</dt>
      <dd title={download.folder}>{folderName(download.folder)}</dd>
      {download.speedLimit !== null && (
        <>
          <dt>Speed limit</dt>
          <dd>
            {download.speedLimit
              ? `${formatLimit(download.speedLimit)}, its own`
              : 'None, ignores the global limit'}
          </dd>
        </>
      )}
      {download.status === 'finished' && best > 0 && (
        <>
          <dt>Best speed</dt>
          <dd>{formatSpeed(best)}</dd>
        </>
      )}
    </>
  )
}
