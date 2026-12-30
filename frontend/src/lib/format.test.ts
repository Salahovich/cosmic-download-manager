import { expect, test } from 'vitest'
import { folderName, formatClock, formatBytes, formatDuration, formatTimeLeft } from './format'

test('sizes match Windows Explorer', () => {
  expect(formatBytes(1)).toBe('1 byte')
  expect(formatBytes(512)).toBe('512 bytes')
  expect(formatBytes(1024 * 1024)).toBe('1.00 MB')
  expect(formatBytes(6.1 * 1024 ** 3)).toBe('6.10 GB')
  expect(formatBytes(412 * 1024 ** 2)).toBe('412 MB')
})

test('a folder goes by its last name', () => {
  expect(folderName('C:\\Users\\You\\Downloads')).toBe('Downloads')
  expect(folderName('C:\\Users\\You\\My files\\')).toBe('My files')
  expect(folderName('D:\\')).toBe('D:')
  expect(folderName('\\\\server\\share')).toBe('share')
  expect(folderName('/home/you/Downloads')).toBe('Downloads')
  expect(folderName('/')).toBe('/')
  expect(folderName('')).toBe('')
})

test('time left uses the largest useful unit', () => {
  expect(formatTimeLeft(0.2)).toBe('1 sec left')
  expect(formatTimeLeft(90)).toBe('2 min left')
  expect(formatTimeLeft(3600)).toBe('1 hr left')
  expect(formatTimeLeft(5400)).toBe('1 hr 30 min left')
  expect(formatTimeLeft(Infinity)).toBe('')
  expect(formatDuration(200 * 3600)).toBe('8 days')
})

test('shows the length of a video as players do', () => {
  expect([19.2, 187, 3765].map(formatClock)).toEqual(['0:19', '3:07', '1:02:45'])
})
