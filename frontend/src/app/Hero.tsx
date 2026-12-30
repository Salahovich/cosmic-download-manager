import { Plus } from 'lucide-react'
import { Logo } from '../ui/Logo'
import { SiteIcon } from '../icons/SiteIcon'
import { siteOf } from '../lib/sites'
import { t } from '../lib/lang'
import { rich } from '../ui/rich'

interface Props {
  /** Fills the page while there is nothing else on it. */
  large: boolean
  dropping: boolean
  /** A link on the clipboard that is not in the list yet. */
  copied?: { link: string; name?: string }
  onAdd: () => void
  onTake: () => void
  onIgnore: () => void
}

/** The way in for new downloads, at the top of the list. */
export function Hero({ large, dropping, copied, onAdd, onTake, onIgnore }: Props) {
  const offer = copied && !dropping
  return (
    <section className="hero" data-large={large || undefined} data-dropping={dropping || undefined}>
      <svg className="hero-art" viewBox="0 0 24 24" aria-hidden>
        <defs>
          {['slow', 'fast', 'even'].map((name) => (
            <linearGradient key={name} id={`trail-${name}`} x1="1" y1="0" x2="0" y2="0.65">
              <stop offset="0" stopColor={`var(--shift-${name})`} stopOpacity="0" />
              <stop offset="1" stopColor={`var(--shift-${name})`} />
            </linearGradient>
          ))}
        </defs>
        <path fill="url(#trail-slow)" d="M11.48 1.52L2.35 7.08A2.6 2.6 0 1 0 5.92 10.65Z" />
        <path fill="url(#trail-fast)" d="M21.64 2.36L5.96 12.25A4.2 4.2 0 1 0 11.75 18.04Z" />
        <path fill="url(#trail-even)" d="M23.78 11.62L14.65 17.18A2.6 2.6 0 1 0 18.22 20.75Z" />
      </svg>
      {offer ? <SiteIcon url={copied.link} size={large ? 56 : 34} quiet /> : <Logo size={large ? 64 : 40} />}
      <div className="hero-text">
        <h2 title={offer ? copied.link : undefined}>
          {dropping
            ? t('Drop it here')
            : offer
              ? (copied.name ?? t('You copied a link'))
              : t('Download anything')}
        </h2>
        <p>
          {offer ? (
            t('Copied from {0}', siteOf(copied.link).name)
          ) : (
            <>
              {rich(
                'Paste a link with {0}',
                <span className="keys">
                  <kbd>Ctrl</kbd> <kbd>V</kbd>
                </span>,
              )}
              <span className="hero-drop">{t(', or drop it anywhere')}</span>
            </>
          )}
        </p>
      </div>
      <div className="hero-actions">
        {offer && (
          <button className="button button-quiet" onClick={onIgnore}>
            {t('Ignore')}
          </button>
        )}
        <button className="button button-primary" onClick={offer ? onTake : onAdd}>
          {offer ? (
            t('Download it')
          ) : (
            <>
              <Plus size={16} aria-hidden /> {t('New download')}
            </>
          )}
        </button>
      </div>
    </section>
  )
}
