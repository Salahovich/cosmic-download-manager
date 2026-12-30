import { AlarmClock, ArrowDown, ArrowRight, LoaderCircle, Magnet } from 'lucide-react'
import { StartOptions } from './StartOptions'
import type { AddFormState } from './useAddForm'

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
  const verb = startAt ? 'Snooze' : inTurn ? 'Queue' : 'Download'
  const ButtonIcon = search ? ArrowRight : startAt ? AlarmClock : ArrowDown
  const button = form.link.text.trim()
    ? 'Add link'
    : search
      ? search.progress
        ? 'Looking'
        : wanted.length
          ? `Choose from ${wanted.length.toLocaleString('en')} ${wanted.length === 1 ? 'file' : 'files'}`
          : 'No files'
      : reading
        ? 'Checking'
        : chosen.length > 1
          ? `${verb} ${chosen.length} files`
          : verb

  return (
    <div className="dialog-actions">
      {staged.length === 0 && (
        <button
          type="button"
          className="button button-quiet add-file"
          onClick={() => filePicker.current?.click()}
        >
          <Magnet size={15} aria-hidden /> Open a .torrent file
        </button>
      )}
      {staged.length > 0 && <StartOptions form={form} />}
      <button type="button" className="button" onClick={props.onCancel}>
        Cancel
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
