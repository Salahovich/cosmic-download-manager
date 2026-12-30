import { Link2 } from 'lucide-react'
import type { AddFormState } from './useAddForm'
import { NOT_A_LINK } from './useLinkText'
import { t } from '../lib/lang'

/** The form before there is a link. */
export function NoLinks({ form: { link, filePicker, openFiles } }: { form: AddFormState }) {
  return (
    <>
      <label className="link-box">
        <Link2 size={17} aria-hidden />
        <input
          type="text"
          aria-label={t('Links to download')}
          data-focus
          spellCheck={false}
          autoComplete="off"
          placeholder={t('Paste one or more links')}
          {...link.field}
        />
      </label>
      {link.badText && link.text.trim() ? (
        <p className="field-error">{NOT_A_LINK}</p>
      ) : (
        <p className="note">
          {t('A file, a video page, a whole playlist, or a torrent. Several links at once work too.')}
        </p>
      )}
      <input
        ref={filePicker}
        type="file"
        accept=".torrent"
        multiple
        hidden
        onChange={(event) => {
          void openFiles([...(event.target.files ?? [])])
          event.target.value = ''
        }}
      />
    </>
  )
}
