// One made-up file that several connections fill, by the rules of Cosmic's engine: each has a stretch of its own,
// and one that is done takes over half of the stretch that would be ready last.

/** What the connections do for each other's speed: one is fast, one is slow, most are in between. */
const PACES = [0.95, 0.42, 1, 0.7, 0.16, 0.82, 0.55, 0.3, 0.9, 0.62]

export class Transfer {
  /** @param blocks how many blocks the file has. @param count how many connections. @param seconds how long it takes. */
  constructor(blocks, count, seconds) {
    /** For each block, which connection brought it, or -1. */
    this.owner = new Int8Array(blocks).fill(-1)
    const paces = Array.from({ length: count }, (_, index) => PACES[index % PACES.length])
    const total = paces.reduce((sum, pace) => sum + pace, 0)
    this.lanes = paces.map((pace, index) => ({
      index,
      pace,
      speed: (pace / total) * (blocks / seconds),
      at: Math.round((index * blocks) / count),
      end: Math.round(((index + 1) * blocks) / count),
      part: 0,
    }))
    this.sent = 0
  }

  get done() {
    return this.sent === this.owner.length
  }

  /** Goes on for some seconds, and tells about each block that begins its way. */
  step(seconds, started) {
    for (const lane of this.lanes) {
      lane.part += lane.speed * seconds
      while (lane.part >= 1) {
        if (lane.at >= lane.end && !this.takeOver(lane)) {
          lane.part = 0
          break
        }
        lane.part--
        this.owner[lane.at] = lane.index
        this.sent++
        started(lane.at++, lane)
      }
    }
  }

  takeOver(lane) {
    const left = (other) => other.end - other.at
    const last = this.lanes.reduce((a, b) => (left(b) / b.speed > left(a) / a.speed ? b : a))
    if (left(last) < 2) {
      if (left(last) < 1) return false
      // The last block of somebody slower.
      lane.at = last.at
      lane.end = last.end
      last.end = last.at
      return true
    }
    const middle = last.at + Math.ceil(left(last) / 2)
    lane.at = middle
    lane.end = last.end
    last.end = middle
    return true
  }
}

const SLOW = [255, 125, 110]
const EVEN = [201, 196, 222]
const FAST = [92, 143, 255]

/** The colour of a speed between 0 and 1, as numbers: red falls behind, blue comes closer. */
export function shift(pace) {
  const [from, to, part] = pace < 0.5 ? [SLOW, EVEN, pace * 2] : [EVEN, FAST, pace * 2 - 1]
  return from.map((value, index) => Math.round(value + (to[index] - value) * part)).join(' ')
}
