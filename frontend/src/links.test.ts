import { expect, test } from 'vitest'
import { findLinks, kindOf, nameFromLink } from './links'

test('finds every link in pasted text once, in order', () => {
  expect(findLinks('get https://a.com/x.zip and http://b.com/y.iso\nhttps://a.com/x.zip')).toEqual([
    'https://a.com/x.zip',
    'http://b.com/y.iso',
  ])
})

test('leaves the punctuation of the sentence out of the link', () => {
  expect(findLinks('(see https://a.com/file.pdf).')).toEqual(['https://a.com/file.pdf'])
  expect(findLinks('https://a.com/File_(1).pdf')).toEqual(['https://a.com/File_(1).pdf'])
})

test('ignores text that is not a web link', () => {
  expect(findLinks('hello ftp://a.com/x file.zip')).toEqual([])
})

test('names a file after the last part of its link', () => {
  expect(nameFromLink('https://a.com/b/My%20File.zip?token=1')).toBe('My File.zip')
  expect(nameFromLink('https://a.com/')).toBe('a.com.html')
  expect(nameFromLink('https://a.com/100%')).toBe('100%')
})

test('knows the kind of a file from its extension', () => {
  expect(kindOf('Movie.MKV')).toBe('video')
  expect(kindOf('backup.tar.gz')).toBe('archive')
  expect(kindOf('README')).toBe('other')
})
