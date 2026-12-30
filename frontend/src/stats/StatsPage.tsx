import { useEffect, useState } from 'react'
import { backend } from '../backend'
import type { Download, Stats } from '../backend/types'
import { NoStatistics } from '../ui/Empty'
import { Titlebar } from '../ui/Titlebar'
import { Report } from './Report'
import { t } from '../lib/lang'

const PERIODS = [7, 30, 90]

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
      <Titlebar title={t('Statistics')}>
        <div className="segments" role="radiogroup" aria-label={t('Period')}>
          {PERIODS.map((period) => (
            <label key={period}>
              <input type="radio" name="period" checked={days === period} onChange={() => setDays(period)} />
              {t('{0} days', period)}
            </label>
          ))}
        </div>
      </Titlebar>
      <div className="list">{stats && (stats.bytes > 0 ? <Report stats={stats} /> : <NoStatistics />)}</div>
    </>
  )
}
