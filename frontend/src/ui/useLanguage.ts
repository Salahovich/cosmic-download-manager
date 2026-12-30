import { useEffect } from 'react'
import type { Language } from '../backend/types'
import { followLanguage } from '../lib/lang'

/** The page has one language from its beginning to its end, so another one begins it again. */
export function useLanguage(language: Language | undefined): void {
  useEffect(() => {
    if (language) followLanguage(language)
  }, [language])
}
