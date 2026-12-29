import assert from 'node:assert/strict'
import { test } from 'node:test'
import { baseName, browserOf, cleanLinks, DEFAULTS, fileLinks, referrerFor, shouldCatch } from './rules.js'

const item = (more) => ({ url: 'https://a.com/get', finalUrl: 'https://cdn.a.com/x.zip', fileSize: 5e7, state: 'in_progress', ...more })

test('catches files, but not small ones or those a page made itself', () => {
  assert.equal(shouldCatch(item(), '', DEFAULTS), true)
  assert.equal(shouldCatch(item({ fileSize: -1, totalBytes: -1 }), '', DEFAULTS), true)
  assert.equal(shouldCatch(item({ fileSize: 1000 }), '', DEFAULTS), false)
  assert.equal(shouldCatch(item({ finalUrl: 'blob:https://a.com/1' }), '', DEFAULTS), false)
  assert.equal(shouldCatch(item({ finalUrl: '', url: 'data:text/plain,x' }), '', DEFAULTS), false)
  assert.equal(shouldCatch(item({ byExtensionId: 'x' }), '', DEFAULTS), false)
  assert.equal(shouldCatch(item({ state: 'complete' }), '', DEFAULTS), false)
  assert.equal(shouldCatch(item(), '', { ...DEFAULTS, catching: false }), false)
})

test('leaves ignored websites alone, also when the file is somewhere else', () => {
  const settings = { ...DEFAULTS, ignored: ['bank.com'] }
  assert.equal(shouldCatch(item({ referrer: 'https://www.bank.com/' }), '', settings), false)
  assert.equal(shouldCatch(item(), 'https://my.bank.com/x', settings), false)
  assert.equal(shouldCatch(item({ finalUrl: 'https://notbank.com/x.zip' }), '', settings), true)
})

test('tells another website only where the link was', () => {
  assert.equal(referrerFor('https://a.com/x', 'https://a.com/list?id=1#top'), 'https://a.com/list?id=1')
  assert.equal(referrerFor('https://b.com/x', 'https://a.com/list?id=1'), 'https://a.com/')
  assert.equal(referrerFor('http://b.com/x', 'https://a.com/list'), '')
  assert.equal(referrerFor('https://b.com/x', 'about:blank'), '')
})

test('finds the files among the links of a page', () => {
  const links = ['https://a.com/a.ZIP?x=1', 'https://a.com/a.ZIP?x=1#b', 'https://a.com/about', 'https://a.com/page.html', 'javascript:1', 'https://a.com/v1.2']
    .map((url) => ({ url }))
    .concat({ url: 'https://a.com/export', download: true })
  assert.deepEqual(fileLinks(links).map(({ url }) => url), ['https://a.com/a.ZIP?x=1', 'https://a.com/export'])
  assert.equal(cleanLinks(links).length, 5)
})

test('knows names and browsers', () => {
  assert.equal(baseName('C:\\Users\\me\\Downloads\\a b.zip'), 'a b.zip')
  assert.equal(baseName('a.zip'), 'a.zip')
  const brands = (...names) => names.map((brand) => ({ brand }))
  assert.equal(browserOf('Mozilla/5.0 Firefox/140.0'), 'firefox')
  assert.equal(browserOf('Chrome/143 Edg/143', brands('Chromium', 'Microsoft Edge')), 'edge')
  assert.equal(browserOf('Chrome/143', brands('Chromium', 'Google Chrome')), 'chrome')
  assert.equal(browserOf('Chrome/143', brands('Chromium', 'Brave')), 'brave')
  assert.equal(browserOf('Chrome/143', brands('Chromium')), 'chromium')
})
