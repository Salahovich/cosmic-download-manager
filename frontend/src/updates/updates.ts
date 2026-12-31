import { useEffect, useState } from 'react'
import { backend } from '../backend'
import type { UpdateStatus } from '../backend/types'
import { formatBytes, formatWhen } from '../lib/format'
import { say, t } from '../lib/lang'

let lastStatus: UpdateStatus | undefined

/** What is known about a newer Cosmic. Keeps the last known value across tab switches. */
export function useUpdates(): UpdateStatus | undefined {
  const [status, setStatus] = useState<UpdateStatus | undefined>(lastStatus)
  useEffect(() => {
    const remember = (next: UpdateStatus): void => {
      lastStatus = next
      setStatus(next)
    }
    const stop = backend.onUpdates(remember)
    void backend.updates().then((now) => {
      lastStatus ??= now
      setStatus((newer) => newer ?? now)
    })
    return stop
  }, [])
  return status
}

export function titleOf({ version, ready, looking }: UpdateStatus): string {
  if (ready) return t('Cosmic {0} is ready', version ?? '')
  if (version && looking) return t('Getting Cosmic {0}', version)
  if (looking) return t('Looking for a newer version')
  return version ? t('There is a Cosmic {0}', version) : t('Updates')
}

export function noteOf(status: UpdateStatus, automatic: boolean): string {
  const { ready, looking, version, size, received, problem, checked } = status
  if (ready)
    return automatic ? t('It is installed when you quit Cosmic, or now.') : t('It is installed when you restart.')
  if (problem) return say(problem)
  if (version && looking) return t('{0} of {1}', formatBytes(received), formatBytes(size))
  if (looking) return t('One moment.')
  return checked ? t('You have the newest version. Last checked: {0}.', formatWhen(checked)) : t('Not checked yet.')
}
