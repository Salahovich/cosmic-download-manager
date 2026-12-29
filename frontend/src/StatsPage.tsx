import { type ReactNode, useEffect, useState } from 'react'
import { backend } from './backend'
import type { Download, FileRecord, Stats } from './backend/types'
import { ColumnChart, LineChart } from './charts'
import { formatBytes, formatDuration, formatSpeed, formatWhen } from './format'
import { NoStatistics } from './Empty'
import { FileIcon } from './FileIcon'
import { KindIcon } from './KindIcon'
import { SiteIcon } from './SiteIcon'
import { siteOf } from './sites'
import { Titlebar } from './Titlebar'
import { VIEW_NAMES } from './views'

const PERIODS = [7, 30, 90]

/** Internet plans are sold in megabits, which count in steps of 1000. */
const formatMegabits = (bytesPerSecond: number): string =>
  `${Math.round((bytesPerSecond * 8) / 1_000_000)} Mbit/s`

const formatDay = (time: number): string =>
  new Date(time).toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' })
const formatShortDay = (time: number): string =>
  new Date(time).toLocaleDateString(undefined, { day: 'numeric', month: 'short' })
const formatClock = (hour: number): string =>
  new Date(2000, 0, 1, hour).toLocaleTimeString(undefined, { hour: 'numeric' })

export function StatsPage({ downloads }: { downloads: Download[] }) {
  const [days, setDays] = useState(30)
  const [stats, setStats] = useState<Stats>()
  const finished = downloads.filter((download) => download.status === 'finished').length

  // Asks again when a download finishes while the page is open.
  useEffect(() => {
    let current = true
    void backend.getStats(days).then((next) => current && setStats(next))
    return () => {
      current = false
    }
  }, [days, finished])

  return (
    <>
      <Titlebar title="Statistics">
        <div className="segments" role="radiogroup" aria-label="Period">
          {PERIODS.map((period) => (
            <label key={period}>
              <input type="radio" name="period" checked={days === period} onChange={() => setDays(period)} />
              {period} days
            </label>
          ))}
        </div>
      </Titlebar>
      <div className="list">{stats && (stats.bytes > 0 ? <Report stats={stats} /> : <NoStatistics />)}</div>
    </>
  )
}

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

function Report({ stats }: { stats: Stats }) {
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

function RecordRow(props: { name: string; file?: FileRecord; value: (file: FileRecord) => string }) {
  const { name, file, value } = props
  if (!file) return null
  return (
    <li>
      <FileIcon name={file.name} kind={file.kind} size={26} />
      <span className="record-name">{name}</span>
      <span className="record-file">{file.name}</span>
      <strong>{value(file)}</strong>
      <span className="record-when">{formatWhen(file.finishedAt)}</span>
    </li>
  )
}

interface RankingEntry {
  name: string
  icon: ReactNode
  files: number
  bytes: number
}

const SHOWN = 6

function Ranking({ entries }: { entries: RankingEntry[] }) {
  const most = Math.max(...entries.map((entry) => entry.files))
  const rest = entries.slice(SHOWN)
  return (
    <>
      <ul className="ranking">
        {entries.slice(0, SHOWN).map(({ name, icon, files, bytes }) => (
          <li key={name}>
            {icon}
            <span className="ranking-name">{name}</span>
            <span className="ranking-size">{formatBytes(bytes)}</span>
            <span className="ranking-files">{files === 1 ? '1 file' : `${files} files`}</span>
            <span className="ranking-bar" style={{ width: `${(files / most) * 100}%` }} />
          </li>
        ))}
      </ul>
      {rest.length > 0 && (
        <p className="note">
          {rest.length} more with {rest.reduce((total, entry) => total + entry.files, 0)} files.
        </p>
      )}
    </>
  )
}
