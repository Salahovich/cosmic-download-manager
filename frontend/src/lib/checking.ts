import type { Download, Status } from '../backend/types'
import { isSnoozed } from './waiting'

/** Whether all of it is there, but Cosmic still looks at it. */
export const isChecking = ({ step }: Pick<Download, 'step'>): boolean =>
  step === 'checking' || step === 'scanning'

/** Whether nothing is left to download, also while Cosmic still looks at it. */
export const isComplete = (download: Pick<Download, 'status' | 'step'>): boolean =>
  download.status === 'finished' || isChecking(download)

/** Whether the security check found something, so that Cosmic does not open the file. */
export const isBlocked = ({ security }: Pick<Download, 'security'>): boolean => security?.rating === 'bad'

/**
 * For the engine a file is finished as soon as all of it is there. For the
 * person it is still on its way until it was checked, so it only counts as finished then.
 */
export const untilChecked = (download: Download): Download =>
  download.status === 'finished' && isChecking(download)
    ? {
        ...download,
        status: 'active',
        received: download.size ?? download.received,
        size: download.size ?? download.received,
      }
    : download

/** What the main button of a download depends on. */
export type MainState = Status | 'snoozed' | 'checking' | 'blocked'

export function mainStateOf(download: Download): MainState {
  if (isChecking(download)) return 'checking'
  if (download.status === 'finished' && isBlocked(download)) return 'blocked'
  return isSnoozed(download) ? 'snoozed' : download.status
}
