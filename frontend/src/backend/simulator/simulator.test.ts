import { expect, test } from 'vitest'
import { Simulator } from './simulator'
import type { Download } from '../types'

const link = (name: string, connections = 4) => ({
  url: `https://example.com/${name}`,
  folder: 'C:\\Downloads',
  connections,
  speedLimit: null,
})

async function only(simulator: Simulator): Promise<Download> {
  return (await simulator.getState()).downloads[0]!
}

test('runs no more downloads than the settings allow, oldest first', async () => {
  const simulator = new Simulator([], { simultaneous: 2 })
  await simulator.add([link('a.zip'), link('b.zip'), link('c.zip')])
  simulator.tick(0.25)
  const { downloads } = await simulator.getState()
  expect(downloads.map((download) => download.status)).toEqual(['active', 'active', 'queued'])
})

test('parts always cover the whole file exactly, through to the end', async () => {
  const simulator = new Simulator([], { securityCheck: false })
  await simulator.add([link('a.zip', 8)])
  simulator.tick(0.25)
  let most = 0
  for (let step = 0; step < 5000; step++) {
    const download = await only(simulator)
    if (download.status === 'finished') break
    const parts = download.parts.toSorted((a, b) => a.start - b.start)
    let next = 0
    for (const part of parts) {
      expect(part.start).toBe(next)
      expect(part.received).toBeLessThanOrEqual(part.length)
      next += part.length
    }
    expect(next).toBe(download.size)
    expect(parts.filter((part) => part.received < part.length).length).toBeLessThanOrEqual(8)
    most = Math.max(most, parts.length)
    simulator.tick(1)
  }
  const download = await only(simulator)
  expect(download.status).toBe('finished')
  expect(download.received).toBe(download.size)
  expect(most).toBeGreaterThan(8)
})

test('pausing keeps progress, and resuming queues it again', async () => {
  const simulator = new Simulator([])
  await simulator.add([link('a.zip')])
  for (let step = 0; step < 4; step++) simulator.tick(0.25)
  const { id, received } = await only(simulator)
  await simulator.pause([id])
  simulator.tick(1)
  expect(await only(simulator)).toMatchObject({ status: 'paused', received, speed: 0 })
  await simulator.resume([id])
  expect(await only(simulator)).toMatchObject({ status: 'queued', received })
})

test('stays under the speed limit', async () => {
  const simulator = new Simulator([], { speedLimit: 1_000_000 })
  await simulator.add([link('a.zip'), link('b.zip')])
  for (let step = 0; step < 4; step++) simulator.tick(0.25)
  const { downloads } = await simulator.getState()
  const total = downloads.reduce((sum, download) => sum + download.speed, 0)
  expect(total).toBeGreaterThan(0)
  expect(total).toBeLessThanOrEqual(1_000_001)
})

test('switches bandwidth modes between slow, moderate and unlimited', async () => {
  const simulator = new Simulator([], { slowSpeed: 500_000, moderateSpeed: 2_000_000 })
  await simulator.add([link('a.zip'), link('b.zip')])
  await simulator.updateSettings({ speedMode: 'slow' })
  for (let step = 0; step < 4; step++) simulator.tick(0.25)
  const slow = (await simulator.getState()).downloads.reduce((sum, d) => sum + d.speed, 0)
  expect(slow).toBeGreaterThan(0)
  expect(slow).toBeLessThanOrEqual(500_001)

  await simulator.updateSettings({ speedMode: 'moderate' })
  for (let step = 0; step < 4; step++) simulator.tick(0.25)
  const moderate = (await simulator.getState()).downloads.reduce((sum, d) => sum + d.speed, 0)
  expect(moderate).toBeGreaterThan(slow)
  expect(moderate).toBeLessThanOrEqual(2_000_001)

  await simulator.updateSettings({ speedMode: 'unlimited' })
  for (let step = 0; step < 4; step++) simulator.tick(0.25)
  const unlimited = (await simulator.getState()).downloads.reduce((sum, d) => sum + d.speed, 0)
  expect(unlimited).toBeGreaterThan(moderate)
})

test('a limit of its own replaces the global limit, in both directions', async () => {
  const simulator = new Simulator([], { speedLimit: 1_000_000 })
  await simulator.add([
    link('shares.zip'),
    { ...link('slower.zip'), speedLimit: 200_000 },
    { ...link('free.zip'), speedLimit: 0 },
  ])
  for (let step = 0; step < 4; step++) simulator.tick(0.25)
  const [shares, slower, free] = (await simulator.getState()).downloads
  expect(shares!.speed).toBeCloseTo(1_000_000, -1)
  expect(slower!.speed).toBeCloseTo(200_000, -1)
  expect(free!.speed).toBeGreaterThan(1_000_000)
})

test('a finished download enters the statistics and stays there after it leaves the list', async () => {
  const simulator = new Simulator([])
  await simulator.add([link('a.zip')])
  for (let step = 0; step < 5000 && (await only(simulator)).status !== 'finished'; step++) simulator.tick(1)
  const { id, size } = await only(simulator)
  await simulator.remove([id])
  const stats = await simulator.getStats(7)
  expect(stats.files).toBe(1)
  expect(stats.largest?.size).toBe(size)
  expect(stats.bytes).toBeCloseTo(size!, -2)
})

test('reads video pages once the tools are there', async () => {
  const simulator = new Simulator([])
  const url = 'https://www.youtube.com/watch?v=x'
  expect(await simulator.inspect(url)).toMatchObject({ video: true, needsTools: true })
  await simulator.installTools()
  const info = await simulator.inspect(url)
  expect(info.qualities?.map(({ id }) => id)).toContain('1080')
  await simulator.add([{ ...link('x'), url, name: 'Film', quality: 'audio' }])
  expect(await only(simulator)).toMatchObject({ name: 'Film.m4a', kind: 'audio', quality: 'audio' })
})

test('a snoozed download starts at its time, before the others', async () => {
  const simulator = new Simulator([], { simultaneous: 1 })
  const startAt = Date.now() + 60
  await simulator.add([{ ...link('later.zip'), startAt }, link('a.zip'), link('b.zip')])
  const states = async () => (await simulator.getState()).downloads.map(({ status }) => status)
  simulator.tick(0.25)
  expect(await states()).toEqual(['queued', 'active', 'queued'])
  const [later, first] = (await simulator.getState()).downloads
  await new Promise((resolve) => setTimeout(resolve, 80))
  await simulator.pause([first!.id])
  simulator.tick(0.25)
  expect(await states()).toEqual(['active', 'paused', 'queued'])
  expect(await only(simulator)).toMatchObject({ startAt: undefined })
  await expect(simulator.snooze([later!.id], Date.now() - 1)).rejects.toThrow('passed')
  await simulator.snooze([later!.id], Date.now() + 60_000)
  expect(await only(simulator)).toMatchObject({ status: 'queued', speed: 0 })
  await simulator.pause([later!.id])
  expect(await only(simulator)).toMatchObject({ status: 'paused', startAt: undefined })
})

test('downloads in the queue go one after another', async () => {
  const simulator = new Simulator([])
  await simulator.add(
    [link('a.zip'), link('b.zip'), link('c.zip')].map((entry) => ({ ...entry, oneByOne: true })),
  )
  const active = async () =>
    (await simulator.getState()).downloads.filter(({ status }) => status === 'active')
  simulator.tick(0.25)
  simulator.tick(0.25)
  expect((await active()).map(({ name }) => name)).toEqual(['a.zip'])
  const last = (await simulator.getState()).downloads[2]!
  await simulator.startNow([last.id])
  simulator.tick(0.25)
  expect((await active()).map(({ name }) => name)).toEqual(['a.zip', 'c.zip'])
})

test('checks a complete file before it is finished, unless that is turned off', async () => {
  for (const securityCheck of [true, false]) {
    const simulator = new Simulator([], { securityCheck })
    await simulator.add([link('virus.zip')])
    const seen: string[] = []
    for (let step = 0; step < 5000 && (await only(simulator)).status !== 'finished'; step++) {
      simulator.tick(1)
      const now = (await only(simulator)).step
      if (now && now !== seen.at(-1)) seen.push(now)
    }
    const download = await only(simulator)
    expect(download.status).toBe('finished')
    expect(seen).toEqual(securityCheck ? ['scanning'] : [])
    expect(download.security?.rating).toBe(securityCheck ? 'bad' : undefined)
  }
})
