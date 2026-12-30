import { type RefObject, useLayoutEffect, useRef } from 'react'
import { ENTER, still } from '../lib/motion'
import { type Change, changeLayout, moveLines, rearrange, turnPage, viewOf } from './listChanges'
import { keepPlace, type Place, placesIn } from './places'

/** What the list looks like as a whole. */
export interface Scene {
  layout: string
  page: number
  view: string
  /** Another one for every search, filter or order. */
  arrangement: object
}

/**
 * Moves what stays in a list to its new place, and fades in and out what comes
 * and goes. The children need a data-id.
 *
 * @param order changes whenever children move, come or go.
 */
export function useListMotion(list: RefObject<HTMLElement | null>, order: string, scene: Scene): void {
  const before = useRef({ order: '', scene, places: new Map<string, Place>(), scroll: 0 })
  const watched = useRef<{ root: HTMLElement; stop: () => void }>(undefined)

  useLayoutEffect(() => {
    const root = list.current
    const last = before.current
    // Places also change without the list, for example with the size of the window.
    if (watched.current?.root !== root) {
      watched.current?.stop()
      watched.current = root
        ? {
            root,
            stop: watch(
              root,
              () => (before.current.places = placesIn(root)),
              (scroll) => (before.current.scroll = scroll),
            ),
          }
        : undefined
    }
    const { layout, page, view, arrangement } = scene
    const same = last.scene.layout === layout && last.scene.page === page && last.scene.view === view
    if (last.order === order && same) {
      last.scene = scene
      return
    }
    const places = root ? placesIn(root) : new Map<string, Place>()
    const frame = root?.closest('.list')
    if (frame && last.scene.layout !== layout && last.scene.view === view) keepPlace(frame, last, places)
    before.current = { order, scene, places, scroll: frame?.scrollTop ?? 0 }
    if (!root || last.places.size === 0 || still.matches) return

    if (last.scene.view !== view) {
      root.animate({ opacity: [0, 1], transform: ['translateY(8px)', 'none'] }, ENTER)
      return
    }

    const change: Change = { root, last, places, view: viewOf(frame) }
    if (last.scene.layout !== layout) changeLayout(change)
    else if (last.scene.page !== page) turnPage(change, page > last.scene.page)
    else if (last.scene.arrangement !== arrangement) rearrange(change)
    else moveLines(change)
  })
}

/** Runs `resized` when the element has another size and has settled, and tells how far its list is scrolled. */
function watch(element: HTMLElement, resized: () => void, scrolled: (top: number) => void): () => void {
  const list = element.closest('.list')
  const scroll = (): void => scrolled(list!.scrollTop)
  list?.addEventListener('scroll', scroll, { passive: true })
  let timer: ReturnType<typeof setTimeout>
  const observer = new ResizeObserver(() => {
    clearTimeout(timer)
    timer = setTimeout(resized, 80)
  })
  observer.observe(element)
  return () => {
    clearTimeout(timer)
    observer.disconnect()
    list?.removeEventListener('scroll', scroll)
  }
}
