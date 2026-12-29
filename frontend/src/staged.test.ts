import { expect, test } from 'vitest'
import type { LinkInfo } from './backend/types'
import { answer, type StagedLink } from './staged'

const info = (url: string, more: Partial<LinkInfo> = {}): LinkInfo => ({
  url,
  name: `Title of ${url}`,
  kind: 'video',
  resumable: true,
  ...more,
})
const staged = (...urls: string[]): StagedLink[] => urls.map((url) => ({ url, name: url, renamed: false }))

test('takes the name of the server, but not over one the person typed', () => {
  const all = staged('a', 'b')
  all[1]!.renamed = true
  const next = answer(answer(all, 'a', info('a')), 'b', info('b'))
  expect(next.map(({ name }) => name)).toEqual(['Title of a', 'b'])
  expect(next.every((link) => link.info)).toBe(true)
})

test('puts the videos of a list in its place, each only once', () => {
  const entries = ['b', 'c', 'c', 'd'].map((url) => info(url))
  const next = answer(staged('a', 'list', 'b'), 'list', info('list', { entries }))
  expect(next.map(({ url }) => url)).toEqual(['a', 'c', 'd', 'b'])
})
