import '@fontsource-variable/dm-sans'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './app/App'
import { smallKey } from './backend'
import { SmallWindow } from './small/SmallWindow'
import './styles/index.css'
import { showLastLook } from './ui/useTheme'

showLastLook()

createRoot(document.getElementById('root')!).render(
  <StrictMode>{smallKey ? <SmallWindow id={smallKey} /> : <App />}</StrictMode>,
)
