import { Call, Events } from '@wailsio/runtime'
import { untilChecked } from '../lib/checking'
import { type Change, merge, type Numbered } from './changes'
import type { AppState } from './types'

const SERVICE = 'github.com/Salahovich/cosmic-download-manager/internal/app.Service'

/** Calls the engine in internal/app. */
export const call = <Result = void>(method: string, ...values: unknown[]): Promise<Result> =>
  Call.ByName(`${SERVICE}.${method}`, ...values)

/** Knows the state of the engine. That only sends what is new, so this keeps the rest. */
export class StateFollower {
  private state: Numbered | undefined
  private listeners = new Set<(state: AppState) => void>()

  /** Listens for changes. */
  start(): () => void {
    const stops = [
      Events.On('changes', ({ data }: { data: Change }) => this.receive(data)),
      Events.On('refresh', () => void this.load()),
    ]
    return () => stops.forEach((stop) => stop())
  }

  async getState(): Promise<AppState> {
    if (!this.state) await this.load()
    return this.state!
  }

  onState(listener: (state: AppState) => void): () => void {
    this.listeners.add(listener)
    return () => this.listeners.delete(listener)
  }

  /** The new state is there when the action resolves. */
  protected async act(method: string, ...values: unknown[]): Promise<void> {
    try {
      await call(method, ...values)
    } finally {
      await this.catchUp()
    }
  }

  /** Waits for the changes that are on their way. The whole list can be long, so it is only read when they get lost. */
  private async catchUp(): Promise<void> {
    const number = await call<number>('Sync')
    const there = (): boolean => (this.state?.number ?? -1) >= number
    if (there()) return
    await new Promise<void>((resolve) => {
      const done = (): void => {
        clearTimeout(timer)
        this.listeners.delete(check)
        resolve()
      }
      const check = (): void => void (there() && done())
      const timer = setTimeout(done, 400)
      this.listeners.add(check)
    })
    if (!there()) await this.load()
  }

  protected async load(): Promise<void> {
    const state = await call<Numbered>('State')
    if (this.state && state.number < this.state.number) return
    this.publish({ ...state, downloads: state.downloads.map(untilChecked) })
  }

  private receive(change: Change): void {
    if (!this.state) return
    const next = merge(this.state, { ...change, downloads: change.downloads.map(untilChecked) })
    if (next === 'missed') void this.load()
    else if (next !== this.state) this.publish(next)
  }

  private publish(state: Numbered): void {
    this.state = state
    for (const listener of this.listeners) listener(state)
  }
}
