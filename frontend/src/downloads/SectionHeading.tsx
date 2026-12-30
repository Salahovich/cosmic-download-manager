import { ChevronRight } from 'lucide-react'
import { backend } from '../backend'
import type { Line } from '../lib/lines'
import { VIEW_NAMES } from '../lib/views'
import { run } from '../ui/run'
import type { Lines } from './useLines'
import { t } from '../lib/lang'

interface Props {
  section: Extract<Line, { kind: 'section' }>
  lines: Lines
  onClear: () => void
}

/** Above the unfinished, the failed and the finished downloads. It can close what is below it. */
export function SectionHeading({ section: { name, count, open }, lines, onClear }: Props) {
  const toggle = (): void => {
    const next = open ? [...lines.closed, name] : [...lines.closed].filter((each) => each !== name)
    void run(() => backend.updateSettings({ closedSections: next.join(' ').trim() }))
  }
  return (
    <li className="section-heading" data-id={`section-${name}`}>
      <h2>
        {/* A search shows everything it finds. */}
        <button aria-expanded={open} disabled={lines.narrowed} onClick={toggle}>
          <ChevronRight size={15} className="chevron" aria-hidden />
          {VIEW_NAMES[name]} <span className="section-count">{count}</span>
        </button>
      </h2>
      {name === 'finished' && (
        <button className="text-button" onClick={onClear}>
          {t('Clear list')}
        </button>
      )}
    </li>
  )
}
