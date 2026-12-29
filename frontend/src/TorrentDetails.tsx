import { useEffect, useState } from 'react'
import { backend } from './backend'
import type { Download, Peer, Swarm, Torrent } from './backend/types'
import { Figure } from './Figure'
import { averageOf, folderName, formatBytes, formatDuration, formatLimit, formatSpeed } from './format'
import { Shut } from './Shut'
import { complain } from './Toast'
import { TorrentFiles } from './TorrentFiles'

/** How often it looks at the others. In milliseconds. */
const OFTEN = 1000
/** More people than this say nothing more. */
const MOST = 8

/** What only the engine knows about a torrent, for as long as somebody looks at it. */
function useSwarm({ id, status, torrent }: Download): Swarm | undefined {
  const [swarm, setSwarm] = useState<Swarm>()
  const busy = status === 'active' || torrent?.sharing
  const files = torrent?.files
  useEffect(() => {
    let current = true
    let timer: ReturnType<typeof setTimeout>
    const look = async (): Promise<void> => {
      const next = await backend.swarm(id).catch(() => undefined)
      if (!current) return
      if (next) setSwarm(next)
      if (busy) timer = setTimeout(look, OFTEN)
    }
    void look()
    return () => {
      current = false
      clearTimeout(timer)
    }
  }, [id, busy, status, files])
  return swarm
}

/** Everything about a torrent that only the curious want to know, and the choice of its files. */
export function TorrentDetails({ download, torrent }: { download: Download; torrent: Torrent }) {
  const swarm = useSwarm(download)
  /** Another choice of files, until it is used. */
  const [skip, setSkip] = useState<number[]>()
  const finished = download.status === 'finished'
  const average = averageOf(download)
  const best = Math.max(download.peakSpeed, average)
  const wanted = skip ?? torrent.skip
  const changed = skip !== undefined && [...skip].sort().join() !== [...torrent.skip].sort().join()
  const files = swarm?.files ?? []
  const people = swarm?.peers ?? []

  const use = (): Promise<void> =>
    backend.edit([download.id], { skip: wanted }).then(
      () => setSkip(undefined),
      (reason: Error) => complain(reason.message),
    )

  return (
    <div className="details">
      <Shut open={files.length > 1}>
        {() => (
          <>
            <TorrentFiles files={files} skip={wanted} onChange={finished ? undefined : setSkip} progress />
            {changed && (
              <div className="torrent-changed">
                <span className="note">
                  {wanted.length === files.length
                    ? 'Choose at least one file.'
                    : 'What you already have of the others stays until it is finished.'}
                </span>
                <button className="button" onClick={() => setSkip(undefined)}>
                  Undo
                </button>
                <button
                  className="button button-primary"
                  disabled={wanted.length === files.length}
                  onClick={() => void use()}
                >
                  Use this choice
                </button>
              </div>
            )}
          </>
        )}
      </Shut>
      <Shut open={people.length > 0}>{() => <People peers={people} />}</Shut>
      {!finished && (
        <dl className="figures nerd">
          <Figure name="Average speed" value={average ? formatSpeed(average) : '–'} />
          <Figure name="Best speed" value={best ? formatSpeed(best) : '–'} />
          <Figure name="Time so far" value={download.seconds >= 1 ? formatDuration(download.seconds) : '–'} />
          <Figure
            name="People"
            value={torrent.peers ? `${torrent.peers}, ${torrent.seeds} with everything` : '–'}
          />
        </dl>
      )}
      <dl className="facts">
        <dt>Given to others</dt>
        <dd>{givenOf(download, torrent)}</dd>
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
        {finished && best > 0 && (
          <>
            <dt>Best speed</dt>
            <dd>{formatSpeed(best)}</dd>
          </>
        )}
        <dt>Torrent</dt>
        <dd>{torrent.hash}</dd>
      </dl>
    </div>
  )
}

function givenOf({ received }: Download, { uploaded, sharing, goal }: Torrent): string {
  const given = uploaded ? formatBytes(uploaded) : 'Nothing yet'
  if (sharing) {
    return goal ? `${given}. Sharing ends at ${formatBytes(goal)}` : `${given}. Sharing until you stop it`
  }
  return uploaded && received ? `${given}, ${(uploaded / received).toFixed(2)} times what you got` : given
}

function People({ peers }: { peers: Peer[] }) {
  const sorted = peers.toSorted((a, b) => b.down + b.up - a.down - a.up || b.has - a.has)
  const rest = sorted.length - MOST
  return (
    <table className="people">
      <thead>
        <tr>
          <th>{peers.length === 1 ? '1 person' : `${peers.length} people`}</th>
          <th>Has</th>
          <th>Sends you</th>
          <th>Gets from you</th>
        </tr>
      </thead>
      <tbody>
        {sorted.slice(0, MOST).map(({ address, program, has, down, up }) => (
          <tr key={address}>
            <td title={address}>{program || address}</td>
            <td>{Math.floor(has * 100)}%</td>
            <td>{down ? formatSpeed(down) : '–'}</td>
            <td>{up ? formatSpeed(up) : '–'}</td>
          </tr>
        ))}
      </tbody>
      {rest > 0 && (
        <tfoot>
          <tr>
            <td colSpan={4}>And {rest} more</td>
          </tr>
        </tfoot>
      )}
    </table>
  )
}
