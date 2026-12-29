import { expect, test } from 'vitest'
import { merge, type Numbered } from './changes'
import type { Download, Settings, ToolsStatus } from './types'

const download = (id: string, received = 0): Download => ({ id, received }) as Download
const tools: ToolsStatus = { ready: false, installing: false, received: 0, size: 9 }
const state: Numbered = {
  number: 4,
  downloads: [download('a'), download('b')],
  groups: [],
  settings: { tries: 5 } as Settings,
  tools,
  whenDone: { action: '' },
}

test('replaces, removes and appends', () => {
  const next = merge(state, { number: 5, downloads: [download('c'), download('b', 9)], removed: ['a'] })
  expect(next).toEqual({
    number: 5,
    downloads: [download('b', 9), download('c')],
    groups: [],
    settings: state.settings,
    tools,
    whenDone: { action: '' },
  })
})

test('takes over what happens when everything is done', () => {
  const whenDone = { action: 'sleep', at: 9 } as const
  expect(merge(state, { number: 5, downloads: [], removed: [], whenDone })).toMatchObject({ whenDone })
})

test('takes over new settings', () => {
  const settings = { tries: 1 } as Settings
  expect(merge(state, { number: 5, downloads: [], removed: [], settings })).toMatchObject({ settings })
})

test('takes over the status of the video tools', () => {
  const ready = { ...tools, ready: true }
  expect(merge(state, { number: 5, downloads: [], removed: [], tools: ready })).toMatchObject({
    tools: ready,
  })
})

test('leaves out changes it already has, and notices missing ones', () => {
  expect(merge(state, { number: 4, downloads: [download('a', 9)], removed: [] })).toBe(state)
  expect(merge(state, { number: 6, downloads: [], removed: [] })).toBe('missed')
})
