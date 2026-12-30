import { type FormEvent, useState } from 'react'
import { run } from '../../ui/run'
import { backend } from '../../backend'
import type { Group } from '../../backend/types'
import { Dialog } from '../../ui/Dialog'
import { t } from '../../lib/lang'

/** Either a group that gets another name, or downloads that become a new one. */
export type GroupTask = { group: Group } | { ids: string[]; suggestion: string }

/** Asks for the name of a group. */
export function GroupDialog(props: {
  task: GroupTask
  /** The downloads are in their new group. */
  onGrouped: () => void
  onClose: () => void
}) {
  const { task, onClose } = props
  const [name, setName] = useState('group' in task ? task.group.name : task.suggestion)
  const same = 'group' in task && task.group.name === name.trim()
  const submit = async (event: FormEvent, close: () => void): Promise<void> => {
    event.preventDefault()
    if (!name.trim()) return
    close()
    const done = await run(() =>
      'group' in task
        ? backend.editGroup(task.group.id, { name: name.trim() })
        : backend.group(task.ids, name.trim()),
    )
    if (done && 'ids' in task) props.onGrouped()
  }
  return (
    <Dialog
      title={'group' in task ? t('Rename group') : t('Group {0} downloads', task.ids.length)}
      className="dialog-small"
      onClose={onClose}
    >
      {(close) => (
        <form className="fields" onSubmit={(event) => submit(event, close)}>
          <label className="field">
            {t('Name')}
            <input
              value={name}
              data-focus
              spellCheck={false}
              onFocus={(event) => event.target.select()}
              onChange={(event) => setName(event.target.value)}
            />
          </label>
          <div className="dialog-actions">
            <button type="button" className="button" onClick={close}>
              {t('Cancel')}
            </button>
            <button className="button button-primary" disabled={!name.trim() || same}>
              {'group' in task ? t('Rename') : t('Group')}
            </button>
          </div>
        </form>
      )}
    </Dialog>
  )
}
