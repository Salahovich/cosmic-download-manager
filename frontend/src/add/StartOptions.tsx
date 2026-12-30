import { AlarmClock, Fingerprint, ListChecks, ListOrdered, ListPlus, X } from 'lucide-react'
import { SnoozePanel } from '../fields/SnoozePicker'
import { formatSoon } from '../lib/waiting'
import { Popover } from '../ui/Popover'
import { SwipeField } from '../ui/SwipeField'
import type { AddFormState } from './useAddForm'
import { t } from '../lib/lang'

/** The buttons beside Download: one more link, the queue, the time, and the checksum. */
export function StartOptions({ form }: { form: AddFormState }) {
  const { link, chosen, inTurn, startAt, setStartAt, compares, comparing, checksum, badChecksum } = form
  return (
    <div className="add-start">
      <SwipeField
        className="add-more"
        label={t('Another link')}
        action={t('Add another link')}
        icon={<ListPlus size={17} />}
        open={link.adding}
        onOpen={link.setLinking}
        placeholder={t('Paste another link')}
        {...link.field}
      />
      <span
        title={
          chosen.length > 1
            ? t('Queue: one after another, when nothing else runs')
            : t('A queue needs two or more files')
        }
      >
        <button
          type="button"
          className="icon-button add-queue"
          aria-label={t('Download one after another')}
          aria-pressed={inTurn}
          disabled={chosen.length < 2}
          onClick={form.toggleTurns}
        >
          {inTurn ? <ListChecks key="on" size={17} className="pop" /> : <ListOrdered size={17} />}
        </button>
      </span>
      {/* The time makes room for the field of another link. */}
      <div
        className="swipe-field add-snooze"
        data-open={(startAt !== undefined && !link.adding && !comparing) || undefined}
        data-set={startAt !== undefined || undefined}
      >
        <Popover
          className="icon-button"
          panelClassName="snooze"
          label={t('Snooze')}
          title={startAt ? t('Starts {0}', formatSoon(startAt)) : t('Snooze: start at a time')}
          trigger={<AlarmClock size={17} />}
        >
          {(close) => (
            <SnoozePanel
              value={startAt}
              onPick={(at) => {
                setStartAt(at)
                close()
              }}
            />
          )}
        </Popover>
        {startAt !== undefined && (
          <>
            <span className="add-snooze-time">{formatSoon(startAt)}</span>
            <button
              type="button"
              className="icon-button"
              aria-label={t('Do not snooze')}
              title={t('Do not snooze')}
              onClick={() => setStartAt(undefined)}
            >
              <X size={14} />
            </button>
          </>
        )}
      </div>
      {compares && (
        <SwipeField
          className="add-checksum"
          label={t('Checksum from the website')}
          action={checksum ? t('Checksum: compared when the file is there') : t('Compare with a checksum')}
          icon={<Fingerprint size={17} />}
          open={comparing && !link.adding}
          onOpen={form.openChecksum}
          placeholder={t('Paste its checksum')}
          value={checksum}
          aria-invalid={badChecksum || undefined}
          data-set={checksum !== '' || undefined}
          onChange={(event) => form.writeChecksum(event.target.value)}
          onKeyDown={(event) => {
            if (event.key !== 'Escape') return
            event.preventDefault()
            form.openChecksum(false)
          }}
        />
      )}
    </div>
  )
}
