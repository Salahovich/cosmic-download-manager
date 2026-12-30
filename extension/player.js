// Runs in every page, and offers to download a video that is playing there. It
// only looks for the address of a video when the person asks for it.
{
  const MANIFEST = /\.(m3u8|mpd)(?=$|[?#&/])/i
  /** Some websites hide what their lists are, so these are read to find out. */
  const MAYBE = /manifest|playlist|m3u|hls|dash|master/i
  const MEDIA =
    /\.(ts|m4s|m4a|aac|mp4|m4v|webm|mov|jpe?g|png|webp|gif|svg|js|css|json|vtt|key|woff2?)(?=$|[?#])/i
  const WHOLE = /\.(mp4|m4v|webm|mov)(?=$|[?#])/i
  const MOST_LISTS = 12
  /** Smaller ones are previews and decoration. */
  const LEAST = { width: 200, height: 112 }
  const SHOWN = 2600

  /** The addresses the page asked for, and how often, in this order. */
  const asked = new Map()
  new PerformanceObserver((list) => {
    for (const { name, initiatorType } of list.getEntries()) {
      if (!/^https?:/i.test(name)) continue
      const script = initiatorType === 'xmlhttprequest' || initiatorType === 'fetch'
      if (MANIFEST.test(name) || (script && (WHOLE.test(name) || (MAYBE.test(name) && !MEDIA.test(name))))) {
        asked.set(name, (asked.get(name) ?? 0) + 1)
      }
    }
  }).observe({ type: 'resource', buffered: true })

  const protectedVideos = new WeakSet()
  const refused = new WeakSet()
  const isDecoration = (video) => video.muted && video.loop && video.autoplay && !video.controls
  const isLarge = ({ width, height }) => width >= LEAST.width && height >= LEAST.height

  /** Live and protected videos have no file that Cosmic could get. */
  const canDownload = (video) =>
    video.readyState > 0 &&
    Number.isFinite(video.duration) &&
    !video.mediaKeys &&
    !protectedVideos.has(video) &&
    !isDecoration(video) &&
    isLarge(video.getBoundingClientRect())

  /** The page has just read it, so it comes from the memory of the browser. */
  async function read(url) {
    for (const credentials of ['same-origin', 'include']) {
      try {
        const reply = await fetch(url, {
          cache: 'force-cache',
          credentials,
          signal: AbortSignal.timeout(4000),
        })
        if (reply.ok) return { url, text: await reply.text() }
      } catch {
        // The website may only allow one of the two.
      }
    }
    return { url, text: '' }
  }

  /** The links around a video, the closest first. */
  function linksNear(video) {
    const found = new Set()
    let around = video
    for (let level = 0; level < 14 && around && found.size < 60; level++) {
      for (const link of around.querySelectorAll?.('a[href]') ?? []) found.add(link.href)
      around = around.parentElement ?? around.getRootNode().host
    }
    return [...found].slice(0, 60)
  }

  async function describe(video) {
    const lists = [...asked.keys()].filter((url) => !WHOLE.test(url) || MANIFEST.test(url))
    const files = [...asked].filter(([url, times]) => times > 1 && WHOLE.test(url) && !MANIFEST.test(url))
    const { width, height } = video.getBoundingClientRect()
    return {
      source: video.currentSrc,
      seconds: video.duration,
      page: location.href,
      near: linksNear(video),
      streams: await Promise.all(lists.slice(0, MOST_LISTS).map(read)),
      files: files.map(([url]) => url),
      size: width * height,
    }
  }

  const videosIn = (root) => [...root.querySelectorAll('video')]
  const roots = new Set([document])

  /** For the panel and the menu of the extension, which run code in the page. */
  globalThis.cosmicVideo = async () => {
    const sizeOf = (video) => video.clientWidth * video.clientHeight
    const all = [...roots].flatMap(videosIn).filter((video) => canDownload(video) && !video.ended)
    const best = all.sort((a, b) => a.paused - b.paused || sizeOf(b) - sizeOf(a))[0]
    return best && describe(best)
  }

  let button
  let current
  let timer

  const LABEL = { ready: 'Download video', busy: 'Looking for the video', done: 'Sent to Cosmic' }
  const DRAWING = {
    logo: [
      'M11.48 1.52L2.35 7.08A2.6 2.6 0 1 0 5.92 10.65Z',
      'M21.64 2.36L5.96 12.25A4.2 4.2 0 1 0 11.75 18.04Z',
      'M23.78 11.62L14.65 17.18A2.6 2.6 0 1 0 18.22 20.75Z',
    ],
    close: ['M6 6l12 12M18 6L6 18'],
  }

  function draw(name, size) {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
    for (const [key, value] of Object.entries({
      viewBox: '0 0 24 24',
      width: size,
      height: size,
      'aria-hidden': true,
      part: name,
    })) {
      svg.setAttribute(key, value)
    }
    DRAWING[name].forEach((shape, index) => {
      const path = document.createElementNS(svg.namespaceURI, 'path')
      path.setAttribute('d', shape)
      path.setAttribute('part', `${name}-${index}`)
      svg.append(path)
    })
    return svg
  }

  /** The styles of the website do not reach inside, and player.css styles the parts. */
  function build() {
    const host = document.createElement('cosmic-download-button')
    const root = host.attachShadow({ mode: 'open' })
    const pill = document.createElement('div')
    const main = document.createElement('button')
    const text = document.createElement('span')
    const close = document.createElement('button')
    pill.part = 'pill'
    main.part = 'main'
    main.type = close.type = 'button'
    text.setAttribute('role', 'status')
    close.part = 'dismiss'
    close.title = 'Hide on this video'
    close.setAttribute('aria-label', close.title)
    main.append(draw('logo', 18), text)
    close.append(draw('close', 14))
    pill.append(main, close)
    root.append(pill)
    // A player below would pause, and a post would open.
    for (const name of [
      'pointerdown',
      'mousedown',
      'pointerup',
      'mouseup',
      'click',
      'dblclick',
      'keydown',
      'keyup',
      'touchstart',
    ]) {
      host.addEventListener(name, (event) => event.stopPropagation())
    }
    main.addEventListener('click', () => void download())
    close.addEventListener('click', () => {
      refused.add(current)
      hide()
    })
    const show = (state, message = LABEL[state]) => {
      pill.dataset.state = state
      pill.part = `pill ${state}`
      text.textContent = message
      main.disabled = state === 'busy'
    }
    show('ready')
    return { host, show, state: () => pill.dataset.state }
  }

  async function download() {
    const video = current
    clearTimeout(timer)
    button.show('busy')
    try {
      const { problem } = await chrome.runtime.sendMessage({
        type: 'sendVideo',
        video: await describe(video),
      })
      if (problem) throw new Error(problem)
      button.show('done')
    } catch (reason) {
      button.show('failed', reason.message)
    }
    timer = setTimeout(hide, 4000)
  }

  function place() {
    if (!button?.host.isConnected || !current) return
    const { top, right, bottom } = current.getBoundingClientRect()
    if (!current.isConnected || bottom < 60 || top > innerHeight - 40) return hide()
    const beside = document.documentElement.clientWidth - right
    // Without "important", player.css would win.
    button.host.style.setProperty('top', `${Math.max(top, 0) + 12}px`, 'important')
    button.host.style.setProperty('right', `${Math.max(beside, 0) + 12}px`, 'important')
  }

  function hide() {
    clearTimeout(timer)
    button?.host.remove()
    button?.show('ready')
    current = undefined
  }

  function offer(video) {
    if (button?.host.isConnected && button.state() !== 'ready') return
    if (refused.has(video) || document.fullscreenElement || !canDownload(video)) return
    button ??= build()
    if (current !== video || !button.host.isConnected) {
      current = video
      document.documentElement.append(button.host)
    }
    place()
    clearTimeout(timer)
    timer = setTimeout(() => {
      if (button.host.matches(':hover, :focus-within')) offer(video)
      else hide()
    }, SHOWN)
  }

  /** Undefined until the first video, because most pages have none. */
  let allowed
  async function check() {
    try {
      allowed = Boolean((await chrome.runtime.sendMessage({ type: 'mayOffer', page: location.href }))?.value)
    } catch {
      // The extension was updated or removed, and this page has the old one.
      allowed = false
    }
  }

  const isInside = ({ left, right, top, bottom }, { clientX, clientY }) =>
    clientX >= left && clientX <= right && clientY >= top && clientY <= bottom

  /** Players cover their video, so the pointer never enters the video itself. */
  function onMove(event) {
    for (const root of roots) if (!root.isConnected) roots.delete(root)
    if (allowed === false) return
    const below = [...roots]
      .flatMap(videosIn)
      .find(
        (video) =>
          (!video.paused || video.played.length) &&
          isInside(video.getBoundingClientRect(), event) &&
          canDownload(video),
      )
    if (below) void consider(below)
  }

  let last = 0
  const listenToPointer = () =>
    document.addEventListener(
      'pointermove',
      (event) => {
        if (event.timeStamp - last < 120) return
        last = event.timeStamp
        lookInto(event.composedPath())
        onMove(event)
      },
      { passive: true, capture: true },
    )

  async function consider(video) {
    if (allowed === undefined) await check()
    if (allowed) offer(video)
  }
  const onPlaying = ({ target }) => target instanceof HTMLVideoElement && void consider(target)

  function watch(root) {
    roots.add(root)
    root.addEventListener('playing', onPlaying, true)
    root.addEventListener('encrypted', ({ target }) => protectedVideos.add(target), true)
  }

  /** Events of a video do not leave a component of the page, but the pointer tells where one is. */
  function lookInto(path) {
    for (const node of path) {
      if (!(node instanceof ShadowRoot) || roots.has(node) || node === button?.host.shadowRoot) continue
      watch(node)
      for (const video of videosIn(node)) if (!video.paused) void consider(video)
    }
  }

  watch(document)
  listenToPointer()
  addEventListener('scroll', place, { passive: true, capture: true })
  addEventListener('resize', place, { passive: true })
  document.addEventListener('fullscreenchange', hide)
  chrome.storage.onChanged.addListener(() => {
    hide()
    if (allowed !== undefined) void check()
  })
  for (const video of videosIn(document)) if (!video.paused) void consider(video)
}
