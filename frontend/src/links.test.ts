import { expect, test } from 'vitest'
import { findLinks, hashOf, isSameLink, kindOf, nameFromLink } from './links'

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

const HASH = 'C9E15763F722F23E98A29DECDFAE341B98D53056'

test('finds magnet links that name a torrent', () => {
  const magnet = `magnet:?xt=urn:btih:${HASH}&dn=Night+Sky&tr=udp%3A%2F%2Ftracker.example.org%3A80`
  expect(findLinks(`<a href="${magnet}"> and https://a.com/b.zip, magnet:?dn=nothing`)).toEqual([
    magnet,
    'https://a.com/b.zip',
  ])
  expect(nameFromLink(magnet)).toBe('Night Sky')
  expect(nameFromLink(`magnet:?xt=urn:btih:${HASH}`)).toBe('Torrent c9e15763')
})

test('knows two links to the same torrent', () => {
  const one = `magnet:?xt=urn:btih:${HASH}&dn=One`
  expect(hashOf(one)).toBe(HASH.toLowerCase())
  expect(isSameLink(one, `magnet:?dn=Two&xt=urn:btih:${HASH.toLowerCase()}`)).toBe(true)
  expect(isSameLink(one, `magnet:?xt=urn:btih:${'a'.repeat(40)}`)).toBe(false)
  expect(isSameLink('https://a.com/1', 'https://a.com/2')).toBe(false)
})
