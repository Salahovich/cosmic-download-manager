import { expect, test } from 'vitest'
import icons from '../icons/siteIcons.json'
import { SITES, siteOf } from './sites'

test('knows a website by its pages and by its file servers', () => {
  expect(siteOf('https://www.youtube.com/watch?v=1').id).toBe('youtube')
  expect(siteOf('https://rr3---sn-4g5e.googlevideo.com/videoplayback').id).toBe('youtube')
  expect(siteOf('https://video.twimg.com/a.mp4').id).toBe('x')
})

test('the closest host wins', () => {
  expect(siteOf('https://drive.google.com/file').id).toBe('googledrive')
  expect(siteOf('https://www.google.com/').id).toBe('google')
})

test('is not fooled by names that only look alike', () => {
  expect(siteOf('https://notyoutube.com/a').id).toBeUndefined()
  expect(siteOf('https://youtube.com.evil.net/a')).toEqual({ name: 'youtube.com.evil.net' })
  expect(siteOf('https://netflix.com/')).toEqual({ name: 'netflix.com' })
})

test('every website has an icon', () => {
  expect(Object.keys(icons).toSorted()).toEqual(SITES.map((site) => site.id).toSorted())
})
