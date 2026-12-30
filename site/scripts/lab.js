// How the number of connections changes the speed, with a server that limits each of them.
import { shift } from './transfer.js'

const EACH = 5
const FILE = 4000
const MOST = 16

function time(seconds) {
  const minutes = Math.floor(seconds / 60)
  const rest = Math.round(seconds % 60)
  if (!minutes) return `${rest} seconds`
  return `${minutes} min${rest ? ` ${rest} s` : ''}`
}

export function startLab(lab) {
  const find = (name) => lab.querySelector(name)
  const slider = find('input[type=range]')
  const pipe = find('.lab-pipe')
  const line = () => Number(find('input[name=line]:checked').value)
  let choosing

  function show() {
    const count = Number(slider.value)
    const most = line()
    const speed = Math.min(count * EACH, most)
    find('.lab-number').textContent = count
    find('.lab-word').textContent = count === 1 ? 'connection' : 'connections'
    find('.lab-most').textContent = `Your line: ${most} MB/s`

    while (pipe.children.length < count) {
      const part = document.createElement('i')
      part.style.width = '0'
      pipe.append(part)
      // Its width has to begin at nothing, or it would not grow.
      part.getBoundingClientRect()
    }
    while (pipe.children.length > count) pipe.lastChild.remove()
    // As many gaps as there are parts, and the padding, do not belong to the line.
    const room = `(100% - ${(Math.max(count, most / EACH) - 1) * 4}px)`
    for (const part of pipe.children) {
      part.style.width = `calc(${room} * ${speed / count / most})`
      part.style.background = `rgb(${shift(Math.min(1, speed / count / EACH) ** 1.6)})`
    }

    const enough = Math.ceil(most / EACH)
    const takes = `A file of 4 GB takes ${time(FILE / speed)}`
    find('.lab-answer').textContent =
      count === 1
        ? `${takes}. ${Math.round((1 - speed / most) * 100)}% of your line does nothing.`
        : count < enough
          ? `${takes} instead of ${time(FILE / EACH)}.`
          : count === enough
            ? `${takes} instead of ${time(FILE / EACH)}. Your line is full.`
            : `${takes}, the same as with ${enough}. Your line is full, and they only share it.`
  }

  /** As the engine does it: two more, as long as that makes the whole at least a tenth faster. */
  function choose() {
    clearTimeout(choosing)
    const speed = (count) => Math.min(count * EACH, line())
    let count = Math.min(4, Math.ceil(line() / EACH))
    const next = () => {
      slider.value = count
      show()
      const more = Math.min(count + 2, MOST)
      if (speed(more) < speed(count) * 1.1) return
      count = more
      choosing = setTimeout(next, 650)
    }
    next()
  }

  slider.addEventListener('input', () => {
    clearTimeout(choosing)
    show()
  })
  for (const radio of lab.querySelectorAll('input[name=line]')) radio.addEventListener('change', show)
  find('.button').addEventListener('click', choose)
  show()
}
