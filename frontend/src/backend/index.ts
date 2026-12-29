import { Dialogs } from '@wailsio/runtime'
import { inDesktop } from '../desktop'
import { Simulator } from './simulator'
import type { Backend } from './types'

class DesktopSimulator extends Simulator {
  /** The folder picker is already the real one when the desktop app is running. */
  override async pickFolder(current: string): Promise<string | undefined> {
    if (!inDesktop) return super.pickFolder(current)
    const picked = await Dialogs.OpenFile({
      Title: 'Choose where to save',
      CanChooseDirectories: true,
      CanChooseFiles: false,
      CanCreateDirectories: true,
    })
    return picked || undefined
  }
}

const simulator = new DesktopSimulator()
simulator.start()

/** Swap this one line for the Go engine when it exists. */
export const backend: Backend = simulator
