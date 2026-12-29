import '@fontsource-variable/dm-sans'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
import { smallKey } from './backend'
import { SmallWindow } from './SmallWindow'
import './styles.css'

createRoot(document.getElementById('root')!).render(
  <StrictMode>{smallKey ? <SmallWindow id={smallKey} /> : <App />}</StrictMode>,
)
