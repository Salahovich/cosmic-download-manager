// The interface of Cosmic itself, in a frame. It loads when somebody asks for it.
export function startDemo(demo) {
  const stage = demo.querySelector('.stage')
  const tabs = [...demo.querySelectorAll('.tabs button')]
  let frame

  function show(view) {
    for (const tab of tabs) tab.setAttribute('aria-pressed', String(tab.dataset.view === view))
    frame?.remove()
    frame = document.createElement('iframe')
    frame.title = 'Cosmic with made-up downloads'
    frame.src = `demo/${view}`
    frame.addEventListener('load', () => frame.toggleAttribute('data-ready', true), { once: true })
    stage.append(frame)
    stage.querySelector('.stage-start')?.remove()
  }

  stage.querySelector('.stage-start').addEventListener('click', () => show(tabs[0].dataset.view))
  for (const tab of tabs) tab.addEventListener('click', () => show(tab.dataset.view))
}
