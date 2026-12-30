interface Point {
  x: number
  y: number
}

export interface Place {
  element: HTMLElement
  left: number
  top: number
  width: number
  height: number
  /** The middle of its file icon, and how wide that is. */
  icon?: Point & { size: number }
}

/** Measured without the animations that may be running. */
function placeOf(element: HTMLElement): Place {
  const { offsetLeft: left, offsetTop: top, offsetWidth: width, offsetHeight: height } = element
  const icon = element.querySelector<HTMLElement>('[data-icon]')
  if (!icon) return { element, left, top, width, height }
  let [x, y] = [icon.offsetWidth / 2, icon.offsetHeight / 2]
  for (
    let at: Element | null = icon;
    at instanceof HTMLElement && at !== element.offsetParent;
    at = at.offsetParent
  ) {
    x += at.offsetLeft
    y += at.offsetTop
  }
  return { element, left, top, width, height, icon: { x, y, size: icon.offsetWidth } }
}

/** What was at the top of the list stays there, although everything has another height now. */
export function keepPlace(
  frame: Element,
  last: { places: Map<string, Place>; scroll: number },
  places: Map<string, Place>,
): void {
  if (!last.scroll) return
  for (const [id, old] of last.places) {
    const place = places.get(id)
    if (!place || old.top + old.height <= last.scroll) continue
    frame.scrollTop = last.scroll + place.top - old.top
    return
  }
}

export function placesIn(root: HTMLElement): Map<string, Place> {
  const places = new Map<string, Place>()
  for (const child of root.children as Iterable<HTMLElement>) {
    if (child.dataset.id && !child.dataset.leaving) places.set(child.dataset.id, placeOf(child))
  }
  return places
}

export interface Block {
  places: Place[]
  height: number
  /** Whether it is at the end, or what is below moves by just this height, and so covers or uncovers all of it. */
  shuts: boolean
}

/** Neighbours in one list that are missing in the other one. */
export function blocksOf(list: Map<string, Place>, other: Map<string, Place>): Block[] {
  const blocks: Block[] = []
  let places: Place[] = []
  const end = (next?: Place, moved?: Place): void => {
    if (!places.length) return
    const { top } = places[0]!
    const height = next ? next.top - top : places.at(-1)!.top + places.at(-1)!.height - top
    const shuts = height > 0 && (!moved || Math.abs(moved.top - top) < 24)
    blocks.push({ places, height, shuts })
    places = []
  }
  for (const [id, place] of list) {
    if (other.has(id)) end(place, other.get(id))
    else places.push(place)
  }
  end()
  return blocks
}
