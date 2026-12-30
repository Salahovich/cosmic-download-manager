import { LoaderCircle, type LucideIcon, ShieldCheck, ShieldQuestion, ShieldX } from 'lucide-react'
import type { Download, Rating } from '../backend/types'
import { isChecking } from '../lib/checking'
import { Popover } from '../ui/Popover'
import { say, t } from '../lib/lang'

/** Good, unsure and bad, each with its own icon, so that nobody has to tell them apart by colour. */
const ICONS: Record<Rating, LucideIcon> = { good: ShieldCheck, unsure: ShieldQuestion, bad: ShieldX }

/**
 * What the security check says, in a few words. A click says why. While the
 * check still runs, it turns in the same place.
 */
export function SecurityMark({ download, size = 13 }: { download: Download; size?: number }) {
  const { security, step } = download
  if (isChecking(download)) {
    return (
      <span className="security" role="status">
        <LoaderCircle size={size} className="spin" aria-hidden />
        {step === 'checking' ? t('Checksum check') : t('Security check')}
      </span>
    )
  }
  if (!security?.rating) return null
  const Icon = ICONS[security.rating]
  return (
    <span className="security" data-rating={security.rating}>
      <Popover
        className="security-button"
        panelClassName="security-panel"
        title={t('Show why')}
        trigger={
          <>
            <Icon size={size} aria-hidden />
            {say(security.title)}
          </>
        }
      >
        {() => (
          <>
            <h3>
              <Icon size={16} aria-hidden />
              {say(security.title)}
            </h3>
            <p>{say(security.detail)}</p>
          </>
        )}
      </Popover>
    </span>
  )
}
