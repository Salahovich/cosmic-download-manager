import { inDesktop } from '../desktop'
import { GoEngine } from './engine'
import { manySamples, Simulator } from './simulator'
import type { Backend } from './types'

function start<Kind extends Backend & { start: () => void }>(backend: Kind): Backend {
  backend.start()
  return backend
}

const many = Number(new URLSearchParams(location.search).get('downloads'))

/** A browser has no Go engine behind it, so `npm run dev` shows made-up downloads. */
export const backend: Backend = start(
  inDesktop ? new GoEngine() : new Simulator(many ? manySamples(many) : undefined),
)
