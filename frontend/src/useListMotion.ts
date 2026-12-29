import { type RefObject, useLayoutEffect, useRef } from 'react'

interface Place {
  element: HTMLElement
  left: number
  top: number
  width: number
  height: number
}

const EASE = 'cubic-bezier(0.2, 0.8, 0.2, 1)'
const still = matchMedia('(prefers-reduced-motion: reduce)')

const placeOf = (element: HTMLElement): Place => ({
  element,
  left: element.offsetLeft,
  top: element.offsetTop,
  width: element.offsetWidth,
  height: element.offsetHeight,
})

/**
 * Moves what stays in a list to its new place, and fades in and out what comes
 * and goes. The children need a data-id.
 *
 * @param order changes whenever children move, come or go.
 * @param scene changes when the whole list becomes another one, such as the next page.
 */
export function useListMotion(list: RefObject<HTMLElement | null>, order: string, scene: string): void {
  const before = useRef({ order, scene, places: new Map<string, Place>() })

  useLayoutEffect(() => {
    const root = list.current
    const last = before.current
    const places = new Map<string, Place>()
    if (root) {
      for (const child of root.children as Iterable<HTMLElement>) {
        if (child.dataset.id && !child.dataset.leaving) places.set(child.dataset.id, placeOf(child))
      }
    }
    before.current = { order, scene, places }
    const first = last.places.size === 0
    if (!root || last.order === order || first || still.matches) return

    const { scrollTop, clientHeight } = root.closest('.list') ?? { scrollTop: 0, clientHeight: innerHeight }
    const visible = ({ top, height }: Place): boolean =>
      top + height > scrollTop - 80 && top < scrollTop + clientHeight + 80

    let arrivals = 0
    for (const [id, place] of places) {
      const old = scene === last.scene ? last.places.get(id) : undefined
      if (!visible(place) && !(old && visible(old))) continue
      if (!old) {
        // New downloads have an entrance of their own.
        if (place.element.dataset.arrival) continue
        place.element.animate(
          { opacity: [0, 1], translate: ['0 10px', '0 0'], scale: [0.985, 1] },
          { duration: 260, delay: Math.min(arrivals++, 12) * 16, easing: EASE, fill: 'backwards' },
        )
        continue
      }
      const [x, y] = [old.left - place.left, old.top - place.top]
      if (!x && !y) continue
      // Added to a move that is still going on, so that a second change does not make it jump.
      place.element.animate(
        { transform: [`translate(${x}px, ${y}px)`, 'translate(0, 0)'] },
        { duration: 340, easing: EASE, composite: 'add' },
      )
    }

    if (scene !== last.scene) return
    for (const [id, old] of last.places) {
      if (places.has(id) || !visible(old) || old.element.isConnected) continue
      // React is done with this element, so it can fade out on its own.
      const { element } = old
      element.dataset.leaving = 'true'
      element.inert = true
      Object.assign(element.style, {
        position: 'absolute',
        left: `${old.left}px`,
        top: `${old.top}px`,
        width: `${old.width}px`,
        margin: '0',
      })
      root.append(element)
      const leave = element.animate(
        { opacity: [1, 0], scale: [1, 0.96] },
        { duration: 190, easing: 'ease-in', fill: 'forwards' },
      )
      // A hidden window does not run animations to their end.
      const end = (): void => element.remove()
      leave.finished.then(end, end)
      setTimeout(end, 600)
    }
  })
}
