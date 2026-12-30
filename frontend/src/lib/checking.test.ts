import { expect, test } from 'vitest'
import type { Download } from '../backend/types'
import { mainStateOf, untilChecked } from './checking'
import { formatAmount } from './format'

const MB = 1024 ** 2
const finished = (rest: Partial<Download>): Download =>
  ({ status: 'finished', received: 5 * MB, finishedAt: 1, ...rest }) as Download

test('a complete file is still on its way until it was checked', () => {
  const during = untilChecked(finished({ step: 'scanning', size: 6 * MB }))
  expect(during).toMatchObject({ status: 'active', received: 6 * MB, size: 6 * MB })
  expect(formatAmount(during)).toBe('6.00 MB')
  expect(mainStateOf(during)).toBe('checking')
  // Without a size from the server, it is as large as what came.
  expect(untilChecked(finished({ step: 'checking' }))).toMatchObject({ status: 'active', size: 5 * MB })
  const after = finished({})
  expect(untilChecked(after)).toBe(after)
})

test('a dangerous file is not offered to be opened', () => {
  const security = { title: '', detail: '' }
  expect(mainStateOf(finished({ security: { ...security, rating: 'bad' } }))).toBe('blocked')
  expect(mainStateOf(finished({ security: { ...security, rating: 'unsure' } }))).toBe('finished')
  expect(mainStateOf(finished({}))).toBe('finished')
})
