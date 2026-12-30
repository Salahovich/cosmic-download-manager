import { useMemo } from 'react'
import { backend } from '../backend'
import { run } from '../ui/run'

/** Whether the sidebar is narrow, and the button for it. */
export const useSidebar = (narrow = false) =>
  useMemo(
    () => ({ narrow, toggle: () => void run(() => backend.updateSettings({ narrowSidebar: !narrow })) }),
    [narrow],
  )
