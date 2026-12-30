import { Window } from '@wailsio/runtime'
import { inDesktop } from '../lib/desktop'

/** The heights of the window, also in internal/app/small.go: as always, with the notice about torrents, and with a list of files. */
export const [LOW, NOTED, TALL] = [250, 344, 480]

export const close = (): void => void (inDesktop && Window.Close())

/** Resolves when the page is on the screen: one frame to draw it, and one to know that it is drawn. */
export const drawn = async (): Promise<void> => {
  // What changed while nobody saw it, such as the colours of the theme, only begins to move now. It is over at once.
  await frame()
  for (const animation of document.getAnimations()) {
    if (Number.isFinite(animation.effect?.getComputedTiming().endTime)) animation.finish()
  }
  await frame()
  await frame()
}

const frame = () => new Promise((resolve) => requestAnimationFrame(resolve))

export const pause = (time: number) => new Promise((resolve) => setTimeout(resolve, time))
