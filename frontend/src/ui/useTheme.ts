import { useEffect } from 'react'
import type { Theme } from '../backend/types'

export function useTheme(theme: Theme = 'system'): void {
  useEffect(() => {
    document.documentElement.style.colorScheme = theme === 'system' ? 'light dark' : theme
  }, [theme])
}
