import { AlarmClock, ArrowDown, ArrowRight, LoaderCircle, Magnet } from 'lucide-react'
import { StartOptions } from './StartOptions'
import type { AddFormState } from './useAddForm'
import { many, t } from '../lib/lang'

/** The last row of the form. */
export function AddActions({ form }: { form: AddFormState }) {
  const {
    props,
    staged,
    chosen,
    search,
    wanted,
    reading,
    inTurn,
    startAt,
    ready,
    sending,
    send,
    filePicker,
  } = form
  const ButtonIcon = search ? ArrowRight : startAt ? AlarmClock : ArrowDown
  // The button is dimmed while there are none.
  const several = Math.max(1, chosen.length)
  const button = form.link.text.trim()
    ? t('Add link')
    : search
      ? search.progress
        ? t('Looking')
        : wanted.length
          ? many(wanted.length, 'Choose from {0} file', 'Choose from {0} files')
          : t('No files')
      : reading
        ? t('Checking')
        : startAt
          ? many(several, 'Snooze', 'Snooze {0} files')
          : inTurn
            ? many(several, 'Queue', 'Queue {0} files')
            : many(several, 'Download', 'Download {0} files')

  return (
    <div className="dialog-actions">
      {staged.length === 0 && (
        <button
          type="button"
          className="button button-quiet add-file"
          onClick={() => filePicker.current?.click()}
        >
          <Magnet size={15} aria-hidden /> {t('Open a .torrent file')}
        </button>
      )}
      {staged.length > 0 && <StartOptions form={form} />}
      <button type="button" className="button" onClick={props.onCancel}>
        {t('Cancel')}
      </button>
      <button
        ref={send}
        className="button button-primary button-send"
        data-sending={sending || undefined}
        disabled={!form.link.text.trim() && !ready}
        data-focus={staged.length > 0 || undefined}
      >
        {button}
        {(search ? search.progress : reading) && !form.link.text.trim() ? (
          <LoaderCircle size={15} className="spin" aria-hidden />
        ) : (
          <ButtonIcon size={15} aria-hidden />
        )}
      </button>
    </div>
  )
}
