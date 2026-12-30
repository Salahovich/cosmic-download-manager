import type { Security } from '../types'

/** How long the security check of a file takes, in seconds. */
export const CHECK = 1.4

/** The name of a file decides what is found in it. */
export function judge(name: string): Security {
  if (name.includes('virus')) {
    return {
      rating: 'bad',
      title: 'Threat found',
      detail: `Your antivirus found something dangerous in ${name}. Cosmic does not open it, and it may be gone already.`,
    }
  }
  if (name.endsWith('.exe')) {
    return {
      rating: 'unsure',
      title: 'Unknown publisher',
      detail: `Your antivirus found nothing, but ${name} does not prove who made it. Open it only if you trust the website.`,
    }
  }
  return { rating: 'good', title: 'No threats found', detail: 'Your antivirus found nothing in it.' }
}
