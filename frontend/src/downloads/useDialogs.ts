import { useMemo, useState } from 'react'
import type { Download, Group } from '../backend/types'
import { suggestGroup } from '../lib/sites'
import type { GroupTask } from './dialogs/GroupDialog'

/** The dialog that is open, and what it is about. There is never more than one. */
export type Task =
  | { kind: 'edit'; id: string }
  | { kind: 'remove'; ids: string[]; deleteFiles: boolean }
  | { kind: 'snooze'; ids: string[] }
  | { kind: 'checksum'; id: string }
  | { kind: 'group'; task: GroupTask }

/** Opens the dialogs of the list. The functions stay the same, so that rows are not drawn again. */
export function useDialogs(downloads: Download[]) {
  const [asked, setTask] = useState<Task>()
  // What it was about may be gone.
  const task = asked && 'id' in asked && !downloads.some(({ id }) => id === asked.id) ? undefined : asked
  const ask = useMemo(
    () => ({
      edit: ({ id }: Download) => setTask({ kind: 'edit', id }),
      remove: (ids: string[], deleteFiles: boolean) => setTask({ kind: 'remove', ids, deleteFiles }),
      removeOne: ({ id }: Download, deleteFiles: boolean) =>
        setTask({ kind: 'remove', ids: [id], deleteFiles }),
      snooze: (ids: string[]) => setTask({ kind: 'snooze', ids }),
      checksum: (id: string) => setTask({ kind: 'checksum', id }),
      group: (downloads: Download[]) =>
        setTask({
          kind: 'group',
          task: { ids: downloads.map(({ id }) => id), suggestion: suggestGroup(downloads) },
        }),
      rename: (group: Group) => setTask({ kind: 'group', task: { group } }),
      /** Another dialog may have opened since. */
      close: (done: Task) => setTask((task) => (task === done ? undefined : task)),
    }),
    [],
  )
  return { task, ask }
}
