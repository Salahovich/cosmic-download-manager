import { expect, test } from 'vitest'
import { findChecksum } from './checksum'

test('finds a checksum in other text and knows its kind by its length', () => {
  const sha = 'E3B0C44298FC1C149AFBF4C8996FB92427AE41E4649B934CA495991B7852B855'
  expect(findChecksum(`SHA256 (file.iso) = ${sha}`)).toEqual({ kind: 'SHA-256', value: sha.toLowerCase() })
  expect(findChecksum('d41d8cd98f00b204e9800998ecf8427e *file.iso')?.kind).toBe('MD5')
  expect(findChecksum('md5:d41d8cd98f00b204e9800998ecf8427e')?.kind).toBe('MD5')
})

test('takes nothing else', () => {
  expect(findChecksum('d41d8cd98f00b204')).toBeUndefined()
  expect(findChecksum('')).toBeUndefined()
})
