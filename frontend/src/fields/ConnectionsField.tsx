import { Stepper } from '../ui/Stepper'
import { t } from '../lib/lang'

/** The engine never opens more for one file. */
const MOST = 32

/** How many connections a file gets. Below 1 it is automatic. */
export function ConnectionsField({ value, onChange }: { value: number; onChange: (value: number) => void }) {
  const less = value > 0 ? () => onChange(value - 1) : undefined
  const more = value < MOST ? () => onChange(value + 1) : undefined
  return (
    <Stepper
      less={t('Fewer connections')}
      more={t('More connections')}
      onLess={less}
      onMore={more}
      role="spinbutton"
      inputMode="numeric"
      autoComplete="off"
      aria-label={t('Connections for each file')}
      aria-valuemin={0}
      aria-valuemax={MOST}
      aria-valuenow={value}
      aria-valuetext={value ? String(value) : t('Automatic')}
      title={value ? undefined : t('Automatic: as many as suit the size and the server')}
      placeholder={t('Auto')}
      value={value || ''}
      onChange={(event) => {
        const { value } = event.target
        if (/^\d*$/.test(value)) onChange(Math.min(MOST, Number(value)))
      }}
      onKeyDown={(event) => {
        const step = event.key === 'ArrowUp' ? more : event.key === 'ArrowDown' ? less : undefined
        if (!step) return
        event.preventDefault()
        step()
      }}
    />
  )
}
