import { useRef } from 'react'
import { AddForm } from './AddForm'
import type { AddProps } from './useAddForm'
import { Dialog, type DialogControl } from '../ui/Dialog'
import { agentTitle, type StagedLink } from './staged'
import { t } from '../lib/lang'

const titleOf = (staged: StagedLink[]): string => {
  const asked = agentTitle(staged)
  if (asked) return asked
  const list = staged[0]?.list
  if (staged.length < 2) return t('New download')
  return list && staged.every((link) => link.list === list) ? list : t('New downloads')
}

/** The popup for new downloads. The small window shows the same form. */
export function AddDialog(props: Omit<AddProps, 'onCancel' | 'onAdded'> & { onClose: () => void }) {
  const { staged, onClose } = props
  const dialog = useRef<DialogControl>(null)
  return (
    <Dialog
      title={titleOf(staged)}
      className={staged.length > 1 ? 'add add-many' : 'add'}
      control={dialog}
      // A long list that was sorted out by hand should not vanish with one stray click.
      dismissable={staged.length < 2}
      onClose={onClose}
    >
      {(close) => <AddForm {...props} onCancel={close} onAdded={(rows) => dialog.current?.closeInto(rows)} />}
    </Dialog>
  )
}
