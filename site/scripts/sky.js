// The top of the page: meteors with the shape of the icon bring the blocks of a file.
import { shift, Transfer } from './transfer.js'

const NAMES = ['sky-survey-1998.zip', 'night-walk-4k.mp4', 'field-recordings.flac', 'star-atlas.iso']
const FALL = 0.85
const still = matchMedia('(prefers-reduced-motion: reduce)')

export function startSky(hero) {
  const canvas = hero.querySelector('.sky')
  const area = hero.querySelector('.file-blocks')
  const tip = hero.querySelector('.file-tip')
  const say = (name, text) => (hero.querySelector(`.file-${name}`).textContent = text)
  const pen = canvas.getContext('2d')
  let grid,
    transfer,
    meteors,
    landed,
    landedAt,
    clock,
    finished,
    round = 0,
    pointer

  function measure() {
    const outer = hero.getBoundingClientRect()
    const box = area.getBoundingClientRect()
    const left = box.left - outer.left
    const width = box.width
    const scale = Math.min(devicePixelRatio, 2)
    canvas.width = Math.round(outer.width * scale)
    canvas.height = Math.round(outer.height * scale)
    pen.setTransform(scale, 0, 0, scale, 0, 0)
    const rows = 5
    const pitch = box.height / rows
    const columns = Math.floor((width + 4) / pitch)
    grid = {
      left,
      top: box.top - outer.top,
      rows,
      columns,
      across: (width + 4) / columns,
      down: pitch,
      width: outer.width,
      height: outer.height,
    }
  }

  function begin() {
    const count = grid.columns * grid.rows
    transfer = new Transfer(count, grid.width < 640 ? 5 : 8, 17)
    landed = 0
    landedAt = new Float32Array(count).fill(-1)
    meteors = []
    clock = 0
    finished = undefined
    say('name', NAMES[round++ % NAMES.length])
  }

  const placeOf = (block) => ({
    x: grid.left + (block % grid.columns) * grid.across,
    y: grid.top + Math.floor(block / grid.columns) * grid.down,
  })

  function land(block) {
    landed++
    landedAt[block] = clock
  }

  function step(seconds) {
    clock += seconds
    transfer.step(seconds, (block, lane) => meteors.push({ block, pace: lane.pace, at: clock }))
    meteors = meteors.filter((meteor) => {
      if (clock - meteor.at < FALL) return true
      land(meteor.block)
      return false
    })
    if (!finished && landed === transfer.owner.length) finished = clock
    if (finished && clock - finished > 2.6) begin()
  }

  function drawBlocks() {
    const lit = pointer && ownerAt(pointer)
    const leaving = finished ? Math.max(0, (clock - finished - 2.1) / 0.5) : 0
    const width = grid.across - 4
    const height = grid.down - 4
    for (let block = 0; block < landedAt.length; block++) {
      const { x, y } = placeOf(block)
      const since = landedAt[block] < 0 ? -1 : clock - landedAt[block]
      const owner = transfer.owner[block]
      pen.globalAlpha = lit !== undefined && owner !== lit ? 0.3 : 1
      pen.fillStyle = '#1c2142'
      round4(x, y, width, height)
      if (since < 0) continue
      pen.globalAlpha *= 1 - leaving
      pen.fillStyle = `rgb(${shift(transfer.lanes[owner].pace)})`
      round4(x, y, width, height)
      // It glows when something falls into it, and once more when the file is complete.
      const wave = finished ? clock - finished - (block % grid.columns) * 0.012 : -1
      const glow = Math.max(1 - since / 0.45, wave > 0 ? 1 - wave / 0.5 : 0, 0)
      if (glow > 0) {
        pen.globalAlpha *= glow * 0.85
        pen.fillStyle = '#fff'
        round4(x, y, width, height)
      }
    }
    pen.globalAlpha = 1
  }

  function round4(x, y, width, height) {
    pen.beginPath()
    pen.roundRect(x, y, width, height, 5)
    pen.fill()
  }

  function drawMeteor({ block, pace, at }) {
    const part = (clock - at) / FALL
    const goal = placeOf(block)
    const way = Math.min(grid.height * 1.05, grid.width * 1.4) * (1 - part ** 1.35)
    const x = goal.x + grid.across / 2 - 2 + way
    const y = goal.y + grid.down / 2 - 2 - way
    const radius = 3 + pace * 3.5
    const tail = radius * (10 + pace * 14)
    // The way of the icon: a round head, and straight edges to a tip far behind it.
    const half = radius * Math.SQRT1_2
    const light = pen.createLinearGradient(x, y, x + tail, y - tail)
    const colour = shift(pace)
    light.addColorStop(0, `rgb(${colour} / 95%)`)
    light.addColorStop(1, `rgb(${colour} / 0%)`)
    pen.globalAlpha = Math.min(1, part * 5)
    pen.fillStyle = light
    pen.beginPath()
    pen.moveTo(x + tail, y - tail)
    pen.lineTo(x - half, y - half)
    pen.arc(x, y, radius, -Math.PI * 0.75, Math.PI * 0.25, true)
    pen.closePath()
    pen.fill()
    pen.globalAlpha = 1
  }

  function draw() {
    pen.clearRect(0, 0, grid.width, grid.height)
    drawBlocks()
    meteors.forEach(drawMeteor)
    const all = landedAt.length
    say('percent', `${Math.floor((landed / all) * 100)}%`)
    say('doing', finished ? 'Complete' : `${transfer.lanes.length} connections`)
    point()
  }

  function ownerAt({ x, y }) {
    const column = Math.floor((x - grid.left) / grid.across)
    const row = Math.floor((y - grid.top) / grid.down)
    if (column < 0 || row < 0 || column >= grid.columns || row >= grid.rows) return undefined
    const owner = transfer.owner[row * grid.columns + column]
    return owner < 0 ? undefined : owner
  }

  function point() {
    const owner = pointer && ownerAt(pointer)
    tip.toggleAttribute('data-on', owner !== undefined)
    if (owner === undefined) return
    const { pace } = transfer.lanes[owner]
    const now = finished ? 0 : Math.sin(clock * 1.7 + owner) * 0.25
    tip.textContent = `Connection ${owner + 1}, ${(pace * 9 + now).toFixed(1)} MB/s`
    const file = area.parentElement
    const edge = file.offsetLeft
    const middle = pointer.x - tip.offsetWidth / 2
    const left = Math.min(Math.max(middle, 8), grid.width - tip.offsetWidth - 8) - edge
    tip.style.transform = `translate(${left}px, ${pointer.y - file.offsetTop - tip.offsetHeight - 18}px)`
  }

  hero.addEventListener('pointermove', (event) => {
    const box = hero.getBoundingClientRect()
    pointer = { x: event.clientX - box.left, y: event.clientY - box.top }
    if (!frame) draw()
  })
  hero.addEventListener('pointerleave', () => {
    pointer = undefined
    if (!frame) draw()
  })

  let frame = 0
  let before
  let visible = true
  function tick(now) {
    // After a pause of the page it goes on, instead of jumping ahead.
    step(Math.min((now - (before ?? now)) / 1000, 0.05))
    before = now
    draw()
    frame = requestAnimationFrame(tick)
  }
  function run() {
    cancelAnimationFrame(frame)
    frame = 0
    before = undefined
    if (still.matches) {
      begin()
      while (landed < landedAt.length * 0.62) step(0.05)
      meteors = []
      draw()
    } else if (visible) frame = requestAnimationFrame(tick)
  }

  const reset = () => {
    measure()
    begin()
    round = Math.max(round - 1, 1)
    // It begins in the middle, so that there is something to see at once.
    while (landed < landedAt.length * 0.3) step(0.05)
    draw()
    run()
  }
  let width = 0
  new ResizeObserver(() => {
    // On a phone, the bar of the browser changes only the height.
    if (Math.abs(hero.clientWidth - width) < 1 && grid) return measure()
    width = hero.clientWidth
    reset()
  }).observe(hero)
  new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting
    if (grid) run()
  }).observe(hero)
  still.addEventListener('change', run)
}
