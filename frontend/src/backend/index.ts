import { inDesktop } from '../lib/desktop'
import { GoEngine, SmallEngine } from './engine'
import { manySamples, securitySamples, torrentSamples } from './simulator/samples'
import { Simulator } from './simulator/simulator'
import type { Backend } from './types'

function start<Kind extends Backend & { start: () => void }>(backend: Kind): Backend {
  backend.start()
  return backend
}

const query = new URLSearchParams(location.search)
/** On the website: how Cosmic looks after the first days, and always dark like the page around it. */
const demo = query.has('demo')
const many = Number(query.get('downloads'))

/** Names the small window this page is in. Undefined in the window of Cosmic. */
export const smallKey = query.get('small') ?? undefined

/** A browser has no Go engine behind it, so `npm run dev` shows made-up downloads. */
export const backend: Backend = start(
  inDesktop
    ? smallKey
      ? new SmallEngine()
      : new GoEngine()
    : new Simulator(
        many
          ? manySamples(many)
          : query.has('torrents')
            ? torrentSamples()
            : query.has('security')
              ? securitySamples()
              : // Its small window has no other downloads to wait for.
                demo && smallKey
                ? []
                : undefined,
        demo ? { theme: 'dark' } : {},
        demo,
      ),
)
