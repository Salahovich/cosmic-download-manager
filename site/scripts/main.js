import { startBrowser } from './browser.js'
import { startDemo } from './demo.js'
import { startLab } from './lab.js'
import { startParts } from './parts.js'
import { startSky } from './sky.js'

startSky(document.querySelector('.hero'))
startDemo(document.querySelector('.demo'))
startLab(document.querySelector('.lab'))
startBrowser(document.querySelector('.browser'))
startParts(document.querySelector('.sources'))

const bar = document.querySelector('.bar')
const ground = () => bar.toggleAttribute('data-over', scrollY > 24)
addEventListener('scroll', ground, { passive: true })
ground()
