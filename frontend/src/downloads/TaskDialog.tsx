import type { Download } from '../backend/types'
import { ChecksumDialog } from './dialogs/ChecksumDialog'
import { EditDialog } from './dialogs/EditDialog'
import { GroupDialog } from './dialogs/GroupDialog'
import { RemoveDialog } from './dialogs/RemoveDialog'
import { SnoozeDialog } from './dialogs/SnoozeDialog'
import type { Task } from './useDialogs'

interface Props {
  task?: Task
  downloads: Download[]
  globalLimit: number
  /** Called when the selected downloads got what was asked for. */
  onDone: () => void
  onClose: () => void
}

/** The dialog for what somebody wants to do with downloads. */
export function TaskDialog({ task, downloads, globalLimit, onDone, onClose }: Props) {
  if (!task) return null
  const byIds = (ids: string[]): Download[] => downloads.filter(({ id }) => ids.includes(id))
  switch (task.kind) {
    case 'edit': {
      const [download] = byIds([task.id])
      return download && <EditDialog download={download} globalLimit={globalLimit} onClose={onClose} />
    }
    case 'remove':
      return <RemoveDialog downloads={byIds(task.ids)} deleteFiles={task.deleteFiles} onClose={onClose} />
    case 'snooze':
      return <SnoozeDialog downloads={byIds(task.ids)} onDone={onDone} onClose={onClose} />
    case 'checksum': {
      const [download] = byIds([task.id])
      return download && <ChecksumDialog download={download} onClose={onClose} />
    }
    case 'group':
      return <GroupDialog task={task.task} onGrouped={onDone} onClose={onClose} />
  }
}
