// An invented page in an invented browser. What appears after a click is Cosmic's real small window.
const still = matchMedia('(prefers-reduced-motion: reduce)')

export function startBrowser(section) {
  const popup = section.querySelector('.popup')
  let frame, from
  let height = 250

  function fit() {
    if (!frame) return
    const scale = Math.min(1, popup.clientWidth / 640)
    frame.style.transform = `scale(${scale})`
    frame.style.height = `${height}px`
    popup.style.height = `${height * scale}px`
  }

  function close() {
    popup.hidden = true
    frame?.remove()
    frame = undefined
    from?.focus({ preventScroll: true })
  }

  for (const button of section.querySelectorAll('[data-link]')) {
    button.addEventListener('click', () => {
      from = button
      height = 250
      frame?.remove()
      frame = document.createElement('iframe')
      frame.title = "Cosmic's small window"
      frame.src = `demo/?demo&small=${encodeURIComponent(button.dataset.link)}`
      frame.addEventListener('load', () => {
        // It has a button that opens Cosmic itself. That one is further up.
        const { href, search } = frame?.contentWindow.location ?? {}
        if (!href?.startsWith('http') || search) return
        close()
        document.querySelector('#demo').scrollIntoView()
        document.querySelector('.stage-start')?.click()
      })
      popup.prepend(frame)
      popup.hidden = true
      popup.getBoundingClientRect()
      popup.hidden = false
      fit()
    })
  }
  // Choosing files needs more room, and Cosmic says how much.
  addEventListener('message', ({ origin, source, data }) => {
    if (origin !== location.origin || !frame || source !== frame.contentWindow || !(data?.height > 0)) return
    height = Math.min(data.height, 480)
    fit()
  })
  popup.querySelector('.popup-close').addEventListener('click', close)
  new ResizeObserver(fit).observe(section)
  film(section.querySelector('.film canvas'))
}

/** The film on the page: stars that turn around the pole, above a hill with a dome. */
function film(canvas) {
  const pen = canvas.getContext('2d')
  const [width, height] = [(canvas.width = 960), (canvas.height = 540)]
  const pole = { x: 620, y: 215 }
  // Always the same sky, without anything random.
  const stars = Array.from({ length: 260 }, (_, index) => ({
    far: 14 + ((index * 137.5) % 760),
    turn: index * 2.39996,
    light: 0.25 + ((index * 61) % 75) / 100,
    colour: ['228 224 244', '92 143 255', '228 224 244', '255 125 110'][index % 4],
  }))
  const night = pen.createLinearGradient(0, 0, 0, height)
  night.addColorStop(0, '#060814')
  night.addColorStop(1, '#27306b')

  function draw(now) {
    const turn = now / 26000
    pen.fillStyle = night
    pen.fillRect(0, 0, width, height)
    pen.lineWidth = 1.6
    for (const star of stars) {
      pen.strokeStyle = `rgb(${star.colour} / ${star.light})`
      pen.beginPath()
      pen.arc(pole.x, pole.y, star.far, star.turn - turn - 0.22, star.turn - turn)
      pen.stroke()
    }
    pen.fillStyle = '#04050d'
    pen.beginPath()
    pen.moveTo(0, 470)
    pen.quadraticCurveTo(300, 380, 560, 440)
    pen.quadraticCurveTo(780, 490, 960, 430)
    pen.lineTo(960, 540)
    pen.lineTo(0, 540)
    pen.fill()
    pen.fillRect(262, 372, 76, 60)
    pen.beginPath()
    pen.arc(300, 374, 42, Math.PI, 0)
    pen.fill()
  }

  let frame = 0
  const tick = (now) => {
    draw(now)
    frame = requestAnimationFrame(tick)
  }
  draw(9000)
  new IntersectionObserver(([entry]) => {
    cancelAnimationFrame(frame)
    if (entry.isIntersecting && !still.matches) frame = requestAnimationFrame(tick)
  }).observe(canvas)
}
