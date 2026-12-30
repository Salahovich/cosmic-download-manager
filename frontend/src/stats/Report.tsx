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
import { isolate, locale, many, t } from '../lib/lang'

/** Internet plans are sold in megabits, which count in steps of 1000. */
const formatMegabits = (bytesPerSecond: number): string =>
  isolate(`${Math.round((bytesPerSecond * 8) / 1_000_000)} Mbit/s`)

const formatDay = (time: number): string =>
  new Date(time).toLocaleDateString(locale, { weekday: 'short', day: 'numeric', month: 'short' })

const formatShortDay = (time: number): string =>
  new Date(time).toLocaleDateString(locale, { day: 'numeric', month: 'short' })

const formatClock = (hour: number): string =>
  new Date(2000, 0, 1, hour).toLocaleTimeString(locale, { hour: 'numeric' })

function comparison(stats: Stats, days: number): string {
  if (!stats.earlierAverageSpeed) return ''
  const change = Math.round((stats.averageSpeed / stats.earlierAverageSpeed - 1) * 100)
  if (change === 0) return t('The same as the {0} days before.', days)
  return change > 0
    ? t('{0} faster than the {1} days before.', `${change}%`, days)
    : t('{0} slower than the {1} days before.', `${-change}%`, days)
}

function rushHour(hours: Stats['hours']): { best: number; text: string } | undefined {
  const known = hours
    .flatMap((speed, hour) => (speed ? [{ speed, hour }] : []))
    .toSorted((a, b) => b.speed - a.speed)
  if (known.length < 3) return undefined
  const best = known[0]!.hour
  const worst = known.at(-1)!.hour
  return { best, text: t('Fastest around {0}, slowest around {1}.', formatClock(best), formatClock(worst)) }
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
      {backend.simulated && <p className="preview-note">{t('Preview with made-up numbers.')}</p>}
      <div className="stats-lead">
        <h2>{t('Your internet downloads at {0} on average', formatSpeed(stats.averageSpeed))}</h2>
        <p>
          {t('That is {0}, the unit internet plans use.', formatMegabits(stats.averageSpeed))}{' '}
          {comparison(stats, days.length)}
        </p>
      </div>

      <dl className="figures">
        <Figure
          name={t('Highest speed')}
          value={peak ? formatSpeed(peak.speed) : t('None')}
          note={peak && formatDay(peak.at)}
        />
        <Figure
          name={t('Downloaded')}
          value={formatBytes(stats.bytes)}
          note={many(stats.files, '{0} file', '{0} files')}
        />
        <Figure
          name={t('Average time')}
          value={stats.files ? formatDuration(stats.averageSeconds) : t('None yet')}
          note={t('for one file')}
        />
        <Figure
          name={t('Average size')}
          value={stats.files ? formatBytes(stats.averageSize) : t('None yet')}
          note={t('for one file')}
        />
      </dl>

      <Block
        title={t('Speed each day')}
        aside={
          <ul className="legend">
            <li>
              <i style={{ background: 'var(--series-1)' }} /> {t('Highest')}
            </li>
            <li>
              <i style={{ background: 'var(--series-2)' }} /> {t('Average')}
            </li>
          </ul>
        }
      >
        <LineChart
          label={t('Highest and average speed each day')}
          height={210}
          positions={positions}
          marks={marks}
          unit="/s"
          format={formatSpeed}
          series={[
            { name: t('Highest'), color: 'var(--series-1)', values: days.map((day) => day.peakSpeed) },
            { name: t('Average'), color: 'var(--series-2)', values: days.map((day) => day.averageSpeed) },
          ]}
        />
      </Block>

      <div className="stats-pair">
        <Block title={t('Speed by time of day')} note={rush?.text}>
          <ColumnChart
            label={t('Average speed for each hour of the day')}
            height={150}
            positions={hours.map((_, hour) => t('{0} to {1}', formatClock(hour), formatClock(hour + 1)))}
            marks={[0, 6, 12, 18].map((hour) => ({ at: hour, label: formatClock(hour) }))}
            unit="/s"
            format={formatSpeed}
            highlight={rush?.best}
            series={[{ name: t('Average speed'), color: 'var(--series-1)', values: hours }]}
          />
        </Block>
        <Block
          title={t('Downloaded each day')}
          note={t('{0} a day on average.', formatBytes(stats.bytes / days.length))}
        >
          <ColumnChart
            label={t('Amount downloaded each day')}
            height={150}
            positions={positions}
            marks={halfMarks}
            format={formatBytes}
            series={[
              { name: t('Downloaded'), color: 'var(--series-1)', values: days.map((day) => day.bytes) },
            ]}
          />
        </Block>
      </div>

      <Block title={t('Records')}>
        <ul className="records">
          <RecordRow name={t('Largest file')} file={stats.largest} value={(file) => formatBytes(file.size)} />
          <RecordRow
            name={t('Longest download')}
            file={stats.longest}
            value={(file) => formatDuration(file.seconds)}
          />
          <RecordRow
            name={t('Fastest download')}
            file={stats.fastest}
            value={(file) => formatSpeed(file.size / file.seconds)}
          />
        </ul>
      </Block>

      <div className="stats-pair">
        <Block title={t('Most used websites')}>
          <Ranking
            entries={sites.map(({ url, files, bytes }) => ({
              name: siteOf(url).name,
              icon: <SiteIcon url={url} size={18} />,
              files,
              bytes,
            }))}
          />
        </Block>
        <Block title={t('Most downloaded file types')}>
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
        <summary>{t('Show the daily numbers as a table')}</summary>
        <table>
          <thead>
            <tr>
              <th>{t('Day')}</th>
              <th>{t('Downloaded')}</th>
              <th>{t('Average speed')}</th>
              <th>{t('Highest speed')}</th>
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
