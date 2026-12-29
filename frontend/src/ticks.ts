const UNITS = ['bytes', 'KB', 'MB', 'GB', 'TB']

export interface Tick {
  value: number
  label: string
}

/** Three to five round steps from zero to just above the largest value, all in one unit. */
export function axisTicks(max: number, suffix = ''): Tick[] {
  let unit = 0
  while (max / 1024 ** unit >= 1000 && unit < UNITS.length - 1) unit++
  if (max / 1024 ** unit < 1 && unit > 0) unit--
  if (max >= 1024 ** (unit + 1) && unit < UNITS.length - 1) unit++
  const scale = 1024 ** unit
  const rough = Math.max(max / scale, 1e-9) / 4
  const power = 10 ** Math.floor(Math.log10(rough))
  const step = [1, 2, 2.5, 5, 10].map((factor) => factor * power).find((size) => size >= rough * 0.999)!
  const count = Math.max(1, Math.ceil(max / scale / step - 0.001))
  return Array.from({ length: count + 1 }, (_, index) => ({
    value: index * step * scale,
    label: index === 0 ? '0' : `${Number((index * step).toFixed(3))} ${UNITS[unit]}${suffix}`,
  }))
}
