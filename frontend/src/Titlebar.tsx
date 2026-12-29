import { Window } from '@wailsio/runtime'
import type { ReactNode } from 'react'
import { drawsWindowButtons, inDesktop } from './desktop'
import { WindowButtons } from './WindowButtons'

/** The top of every page: its name, its own controls, and the window buttons. */
export function Titlebar({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <header
      className="titlebar"
      data-window-buttons={drawsWindowButtons || undefined}
      onDoubleClick={(event) => {
        if (inDesktop && event.target === event.currentTarget) void Window.ToggleMaximise()
      }}
    >
      <h1>{title}</h1>
      <div className="titlebar-actions">{children}</div>
      {drawsWindowButtons && <WindowButtons />}
    </header>
  )
}
