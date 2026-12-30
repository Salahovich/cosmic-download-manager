// Three small examples: files in an archive, the pieces of a torrent, and the qualities of a video.
const FILES = [
  ['Orion.tif', 412, true],
  ['Andromeda.tif', 538, false],
  ['Lyra.tif', 387, false],
  ['Cassiopeia.tif', 604, false],
  ['Catalogue.pdf', 18, true],
  ['Raw data.csv', 141, false],
  ['Calibration.zip', 96, false],
  ['Read me.txt', 1, true],
]
const QUALITIES = [
  ['4K', '1.3 GB'],
  ['1440p', '690 MB'],
  ['1080p', '340 MB'],
  ['720p', '180 MB'],
  ['Sound only', '12 MB'],
]

function element(name, content = [], more = {}) {
  const made = Object.assign(document.createElement(name), more)
  made.append(...[content].flat())
  return made
}

const size = (mb) => (mb >= 1000 ? `${(mb / 1000).toFixed(1)} GB` : `${mb} MB`)

function archive(article) {
  const picker = article.querySelector('.picker')
  const all = FILES.reduce((sum, [, mb]) => sum + mb, 0)
  for (const [name, mb, checked] of FILES) {
    const box = element('input', [], { type: 'checkbox', checked, value: mb })
    picker.append(element('label', [box, element('span', name), element('span', size(mb))]))
  }
  const show = () => {
    const chosen = [...picker.querySelectorAll(':checked')]
    const sum = chosen.reduce((total, box) => total + Number(box.value), 0)
    article.querySelector('.picker-sum').textContent = chosen.length
      ? `${size(sum)} to download${sum < all ? `, not ${size(all)}` : ''}.`
      : 'Tick a file to download it.'
  }
  picker.addEventListener('change', show)
  show()
}

function torrent(article) {
  const pieces = article.querySelector('.pieces')
  // Whole rows, whatever the width is now.
  const count = getComputedStyle(pieces).gridTemplateColumns.split(' ').length * 6
  // Eight files, and the pieces of a torrent come in no order.
  const fileOf = (at) => Math.floor((at / count) * 8)
  for (let at = 0; at < count; at++) {
    const luck = (Math.sin(at * 127.1 + 311.7) * 43758.5453) % 1
    const chance = Math.abs(luck)
    const state = [2, 5].includes(fileOf(at))
      ? 'skipped'
      : chance < 0.52
        ? 'there'
        : chance < 0.58
          ? 'nobody'
          : chance < 0.66
            ? 'coming'
            : 'missing'
    pieces.append(element('i', [], { className: `is-${state}` }))
  }
  const light = (at) => {
    pieces.toggleAttribute('data-pointing', at >= 0)
    ;[...pieces.children].forEach((piece, index) =>
      piece.toggleAttribute('data-lit', at >= 0 && fileOf(index) === fileOf(at)),
    )
  }
  pieces.addEventListener('pointerover', (event) => {
    if (event.target !== pieces) light([...pieces.children].indexOf(event.target))
  })
  pieces.addEventListener('pointerleave', () => light(-1))

  // What is arriving gets there, and then something else begins.
  if (matchMedia('(prefers-reduced-motion: reduce)').matches) return
  const any = (state) => {
    const some = pieces.querySelectorAll(`.is-${state}`)
    return some[Math.floor(Math.random() * some.length)]
  }
  let timer
  new IntersectionObserver(([entry]) => {
    clearInterval(timer)
    if (!entry.isIntersecting) return
    timer = setInterval(() => {
      const next = any('missing')
      if (!next) return clearInterval(timer)
      const ready = any('coming')
      if (ready) ready.className = 'is-there'
      next.className = 'is-coming'
    }, 420)
  }).observe(pieces)
}

function video(article) {
  article
    .querySelector('.qualities')
    .append(
      ...QUALITIES.map(([name, about], index) =>
        element('label', [
          element('input', [], { type: 'radio', name: 'quality', checked: index === 0 }),
          name,
          element('small', about),
        ]),
      ),
    )
}

export function startParts(section) {
  archive(section.querySelector('.archive'))
  torrent(section.querySelector('.torrent'))
  video(section.querySelector('.video'))
}
