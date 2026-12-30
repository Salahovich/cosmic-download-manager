import type { ReactNode } from 'react'
import { backend } from '../backend'
import type { Stats } from '../backend/types'
import { KindIcon } from '../icons/KindIcon'
import { SiteIcon } from '../icons/SiteIcon'
import { formatBytes, formatDuration, formatSpeed } from '../lib/format'
import { siteOf } from '../lib/sites'
import { VIEW_NAMES } from '../lib/views'
import { ColumnChart, LineChart } from './charts'
import { Ranking, RecordRow } from './Rankings'

/** Internet plans are sold in megabits, which count in steps of 1000. */
const formatMegabits = (bytesPerSecond: number): string =>
  `${Math.round((bytesPerSecond * 8) / 1_000_000)} Mbit/s`

const formatDay = (time: number): string =>
  new Date(time).toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' })

const formatShortDay = (time: number): string =>
  new Date(time).toLocaleDateString(undefined, { day: 'numeric', month: 'short' })

const formatClock = (hour: number): string =>
  new Date(2000, 0, 1, hour).toLocaleTimeString(undefined, { hour: 'numeric' })

function comparison(stats: Stats, days: number): string {
  if (!stats.earlierAverageSpeed) return ''
  const change = Math.round((stats.averageSpeed / stats.earlierAverageSpeed - 1) * 100)
  if (change === 0) return `The same as the ${days} days before.`
  return `${Math.abs(change)}% ${change > 0 ? 'faster' : 'slower'} than the ${days} days before.`
}

function rushHour(hours: Stats['hours']): { best: number; text: string } | undefined {
  const known = hours
    .flatMap((speed, hour) => (speed ? [{ speed, hour }] : []))
    .toSorted((a, b) => b.speed - a.speed)
  if (known.length < 3) return undefined
  const best = known[0]!.hour
  const worst = known.at(-1)!.hour
  return { best, text: `Fastest around ${formatClock(best)}, slowest around ${formatClock(worst)}.` }
}

export function Report({ stats }: { stats: Stats }) {
  const { days, hours, kinds, sites, peak } = stats
  const rush = rushHour(hours)
  const every = Math.ceil(days.length / 6)
  const marks = days.flatMap(({ at }, index) =>
    (days.length - 1 - index) % every === 0 ? [{ at: index, label: formatShortDay(at) }] : [],
  )
  const halfMarks = marks.filter((_, index) => (marks.length - 1 - index) % 2 === 0)
  const positions = days.map(({ at }) => formatDay(at))

  return (
    <div className="stats">
      {backend.simulated && <p className="preview-note">Preview with made-up numbers.</p>}
      <div className="stats-lead">
        <h2>Your internet downloads at {formatSpeed(stats.averageSpeed)} on average</h2>
        <p>
          That is {formatMegabits(stats.averageSpeed)}, the unit internet plans use.{' '}
          {comparison(stats, days.length)}
        </p>
      </div>

      <dl className="figures">
        <Figure
          name="Highest speed"
          value={peak ? formatSpeed(peak.speed) : 'None'}
          note={peak && formatDay(peak.at)}
        />
        <Figure
          name="Downloaded"
          value={formatBytes(stats.bytes)}
          note={stats.files === 1 ? '1 file' : `${stats.files} files`}
        />
        <Figure
          name="Average time"
          value={stats.files ? formatDuration(stats.averageSeconds) : 'None yet'}
          note="for one file"
        />
        <Figure
          name="Average size"
          value={stats.files ? formatBytes(stats.averageSize) : 'None yet'}
          note="for one file"
        />
      </dl>

      <Block
        title="Speed each day"
        aside={
          <ul className="legend">
            <li>
              <i style={{ background: 'var(--series-1)' }} /> Highest
            </li>
            <li>
              <i style={{ background: 'var(--series-2)' }} /> Average
            </li>
          </ul>
        }
      >
        <LineChart
          label="Highest and average speed each day"
          height={210}
          positions={positions}
          marks={marks}
          unit="/s"
          format={formatSpeed}
          series={[
            { name: 'Highest', color: 'var(--series-1)', values: days.map((day) => day.peakSpeed) },
            { name: 'Average', color: 'var(--series-2)', values: days.map((day) => day.averageSpeed) },
          ]}
        />
      </Block>

      <div className="stats-pair">
        <Block title="Speed by time of day" note={rush?.text}>
          <ColumnChart
            label="Average speed for each hour of the day"
            height={150}
            positions={hours.map((_, hour) => `${formatClock(hour)} to ${formatClock(hour + 1)}`)}
            marks={[0, 6, 12, 18].map((hour) => ({ at: hour, label: formatClock(hour) }))}
            unit="/s"
            format={formatSpeed}
            highlight={rush?.best}
            series={[{ name: 'Average speed', color: 'var(--series-1)', values: hours }]}
          />
        </Block>
        <Block
          title="Downloaded each day"
          note={`${formatBytes(stats.bytes / days.length)} a day on average.`}
        >
          <ColumnChart
            label="Amount downloaded each day"
            height={150}
            positions={positions}
            marks={halfMarks}
            format={formatBytes}
            series={[{ name: 'Downloaded', color: 'var(--series-1)', values: days.map((day) => day.bytes) }]}
          />
        </Block>
      </div>

      <Block title="Records">
        <ul className="records">
          <RecordRow name="Largest file" file={stats.largest} value={(file) => formatBytes(file.size)} />
          <RecordRow
            name="Longest download"
            file={stats.longest}
            value={(file) => formatDuration(file.seconds)}
          />
          <RecordRow
            name="Fastest download"
            file={stats.fastest}
            value={(file) => formatSpeed(file.size / file.seconds)}
          />
        </ul>
      </Block>

      <div className="stats-pair">
        <Block title="Most used websites">
          <Ranking
            entries={sites.map(({ url, files, bytes }) => ({
              name: siteOf(url).name,
              icon: <SiteIcon url={url} size={18} />,
              files,
              bytes,
            }))}
          />
        </Block>
        <Block title="Most downloaded file types">
          <Ranking
            entries={kinds.map(({ kind, files, bytes }) => ({
              name: VIEW_NAMES[kind],
              icon: <KindIcon kind={kind} />,
              files,
              bytes,
            }))}
          />
        </Block>
      </div>

      <details className="stats-table">
        <summary>Show the daily numbers as a table</summary>
        <table>
          <thead>
            <tr>
              <th>Day</th>
              <th>Downloaded</th>
              <th>Average speed</th>
              <th>Highest speed</th>
            </tr>
          </thead>
          <tbody>
            {days
              .filter((day) => day.bytes > 0)
              .toReversed()
              .map((day) => (
                <tr key={day.at}>
                  <td>{formatDay(day.at)}</td>
                  <td>{formatBytes(day.bytes)}</td>
                  <td>{formatSpeed(day.averageSpeed ?? 0)}</td>
                  <td>{formatSpeed(day.peakSpeed ?? 0)}</td>
                </tr>
              ))}
          </tbody>
        </table>
      </details>
    </div>
  )
}

function Figure({ name, value, note }: { name: string; value: string; note?: string }) {
  return (
    <div>
      <dt>{name}</dt>
      <dd>{value}</dd>
      {note && <dd className="figure-note">{note}</dd>}
    </div>
  )
}

function Block(props: { title: string; note?: string; aside?: ReactNode; children: ReactNode }) {
  return (
    <section className="block">
      <header>
        <h3>{props.title}</h3>
        {props.aside}
      </header>
      {props.children}
      {props.note && <p className="note">{props.note}</p>}
    </section>
  )
}
