import type { Browser } from '../types'
import { browser } from './defaults'

/** Made-up browsers, whose extension speaks a moment after they were set up. */
export class Browsers {
  list = [
    browser('chrome', 'Google Chrome', 'chrome://extensions', 'chromium'),
    browser('edge', 'Microsoft Edge', 'edge://extensions', 'chromium'),
    browser('firefox', 'Firefox', 'about:debugging#/runtime/this-firefox', 'firefox\\manifest.json'),
    browser('opera', 'Opera', 'opera://extensions', 'chromium'),
    browser('brave', 'Brave', 'brave://extensions', 'chromium'),
  ]
  private listeners = new Set<() => void>()

  onChange(listener: () => void): () => void {
    this.listeners.add(listener)
    return () => this.listeners.delete(listener)
  }

  setUp(id: string): void {
    this.change(id, { setUp: true })
    setTimeout(() => this.change(id, { seen: Date.now() }), 6000)
  }

  disconnect(id: string): void {
    this.change(id, { setUp: false, seen: 0 })
  }

  private change(id: string, changes: Partial<Browser>): void {
    this.list = this.list.map((one) => (one.id === id ? { ...one, ...changes } : one))
    for (const listener of this.listeners) listener()
  }
}
