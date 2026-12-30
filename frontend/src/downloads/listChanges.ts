import { ENTER, MOVE } from '../lib/motion'
import { entrance, leave, uncover } from './listEffects'
import { type Block, blocksOf, type Place } from './places'
import { rtl } from '../lib/lang'

/** The part of the list that can be seen. */
type View = Pick<Element, 'scrollTop' | 'clientHeight' | 'scrollHeight'>

/** Read once, before anything is added to the list. */
export function viewOf(frame?: Element | null): View {
  const { scrollTop, clientHeight, scrollHeight } = frame ?? {
    scrollTop: 0,
    clientHeight: innerHeight,
    scrollHeight: 0,
  }
  return { scrollTop, clientHeight, scrollHeight }
}

/** Something that happened to the list, with everything's place before and after it. */
export interface Change {
  root: HTMLElement
  last: { places: Map<string, Place>; scroll: number }
  places: Map<string, Place>
  view: View
}

const visibleIn =
  ({ scrollTop, clientHeight }: View) =>
  ({ top, height }: Place): boolean =>
    top + height > scrollTop - 80 && top < scrollTop + clientHeight + 80

const AROUND_GROUP = '.group, [data-grouped]'

/** What fades in around an icon that is there already. */
const AROUND_ICON =
  '.ring > :not([data-icon]), .card-name, .card-note, .row-title, .row-side, .row-actions, .progress, .row-failure, .row-details'

/** Rows become cards, or cards become rows. */
export function changeLayout({ last, places, view }: Change): void {
  const isVisible = visibleIn(view)
  const scrolled = view.scrollTop - last.scroll
  const wasVisible = ({ top, height }: Place): boolean =>
    top + height > last.scroll && top < last.scroll + view.clientHeight
  for (const [id, place] of places) {
    if (!isVisible(place)) continue
    const old = last.places.get(id)
    const { icon, element } = place
    // A heading looks the same in both, so it only goes to its new place.
    if (old?.element === element && wasVisible(old)) {
      const y = old.top + scrolled - place.top
      if (y) element.animate({ transform: [`translateY(${y}px)`, 'none'] }, MOVE)
      continue
    }
    const from = old?.icon && { ...old.icon, y: old.icon.y + scrolled }
    const fresh = from && icon ? element.querySelectorAll(AROUND_ICON) : [element]
    // Only the start is given, because some of these stay invisible, such as the ring of a finished file.
    for (const part of fresh)
      part.animate([{ opacity: 0, offset: 0 }], { ...ENTER, delay: 110, fill: 'backwards' })
    // The line below a group is there in both, so it stays.
    const lined = !element.dataset.grouped && element.previousElementSibling?.matches(AROUND_GROUP)
    for (const pseudoElement of lined ? ['::before'] : ['::before', '::after'])
      element.animate([{ opacity: 0, offset: 0 }], {
        ...ENTER,
        delay: 110,
        fill: 'backwards',
        pseudoElement,
      })
    // The icons fly from their rows to their cards, and back.
    if (!from || !icon) continue
    element.querySelector('[data-icon]')!.animate(
      {
        transform: [
          `translate(${from.x - icon.x}px, ${from.y - icon.y}px) scale(${from.size / icon.size})`,
          'none',
        ],
      },
      { ...MOVE, duration: 400 },
    )
  }
}

export function turnPage({ places, view }: Change, forward: boolean): void {
  const isVisible = visibleIn(view)
  const enter = entrance()
  // The next page comes from the right, the one before from the left.
  const from = forward !== rtl ? 28 : -28
  for (const place of places.values()) if (isVisible(place)) enter(place, from, 0)
}

/** Another search, filter or order. */
export function rearrange({ last, places, view }: Change): void {
  const isVisible = visibleIn(view)
  // Everything can cross everything here, so each one only hints at where it came from.
  for (const [id, place] of places) {
    if (!isVisible(place)) continue
    const old = last.places.get(id)
    const [x, y] = old ? [old.left - place.left, old.top - place.top] : [0, 0]
    if (old && !x && !y) continue
    const way = Math.min(1, 24 / (Math.hypot(x, y) || 24))
    place.element.animate(
      {
        opacity: [old ? 0.25 : 0, 1],
        transform: [old ? `translate(${x * way}px, ${y * way}px)` : 'translateY(8px)', 'none'],
      },
      ENTER,
    )
  }
}

/** Lines came, went or moved. */
export function moveLines({ root, last, places, view }: Change): void {
  const isVisible = visibleIn(view)
  const enter = entrance()
  // A list that became short cannot stay scrolled as far as it was.
  const pulled = view.scrollTop < last.scroll && view.scrollTop >= view.scrollHeight - view.clientHeight - 1
  const shift = pulled ? view.scrollTop - last.scroll : 0
  const reachOf = ({ places: [first], height }: Block, by = 0): number =>
    Math.max(1, Math.min(height, view.scrollTop + view.clientHeight - first!.top - by))
  const opening = blocksOf(places, last.places)
  const closing = blocksOf(last.places, places)
  // What moves in or out of sight goes as far as the edge that it follows, however long the block is.
  const reach = Math.min(
    ...opening.filter(({ shuts }) => shuts).map((block) => reachOf(block)),
    ...closing.filter(({ shuts }) => shuts).map((block) => reachOf(block, shift)),
  )

  for (const [id, place] of places) {
    const old = last.places.get(id)
    if (!old || !(isVisible(place) || isVisible(old))) continue
    const x = old.left - place.left
    let y = old.top + shift - place.top
    if (!x && !y) continue
    let end = 0
    if (Math.abs(y) > reach + Math.abs(shift)) {
      const far = Math.sign(y) * reach
      if (isVisible(place)) y = far
      else end = y - far
    }
    // Added to a move that is still going on, so that a second change does not make it jump.
    place.element.animate(
      { transform: [`translate(${x}px, ${y}px)`, `translate(0, ${end}px)`] },
      { ...MOVE, composite: 'add' },
    )
  }

  for (const block of opening) {
    for (const place of block.places) {
      // New downloads have an entrance of their own.
      if (!isVisible(place) || place.element.dataset.arrival) continue
      if (block.shuts) uncover(place, place.top - block.places[0]!.top, reachOf(block))
      else enter(place, 0, -10)
    }
  }

  for (const block of closing) {
    const seen = block.places.filter(
      (old) => isVisible({ ...old, top: old.top + shift }) && !old.element.isConnected,
    )
    if (seen.length) leave(root, seen, block, reachOf(block, shift), shift)
  }
}
