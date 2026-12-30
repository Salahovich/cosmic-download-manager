import type { UpdateStatus } from '../types'
import { MB, pause } from './chance'

/** A made-up newer version, which is always found. */
export class Updates {
  status: UpdateStatus = {
    current: __APP_VERSION__,
    possible: true,
    looking: false,
    notes: [],
    size: 0,
    received: 0,
    ready: false,
  }
  private listeners = new Set<(status: UpdateStatus) => void>()

  onChange(listener: (status: UpdateStatus) => void): () => void {
    this.listeners.add(listener)
    return () => this.listeners.delete(listener)
  }

  async look(): Promise<void> {
    this.change({ looking: true })
    await pause(400)
    const size = 14 * MB
    const notes = [
      'Downloads torrents, with only the files you choose.',
      'Waits for the internet and goes on by itself.',
      'Compares a file with its checksum.',
    ]
    for (const part of [0, 0.4, 0.8]) {
      this.change({ version: '9.9.0', notes, size, received: size * part, checked: Date.now() })
      await pause(400)
    }
    this.change({ looking: false, received: size, ready: true })
  }

  private change(changes: Partial<UpdateStatus>): void {
    this.status = { ...this.status, ...changes }
    for (const listener of this.listeners) listener(this.status)
  }
}
