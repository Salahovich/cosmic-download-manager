import { type KeyboardEvent, type PointerEvent, type ReactNode, useEffect, useRef, useState } from 'react'
import { axisTicks } from '../lib/ticks'
import { t } from '../lib/lang'

const LEFT = 62
const RIGHT = 8
const TOP = 8
const BOTTOM = 22

interface Series {
  name: string
  color: string
  /** Undefined where there is nothing to show. */
  values: (number | undefined)[]
}

interface ChartProps {
  /** Says what the chart shows, for screen readers. */
  label: string
  height: number
  /** The names of all positions, for the tooltip. */
  positions: string[]
  /** Some positions with a short name for the axis. */
  marks: { at: number; label: string }[]
  series: Series[]
  /** Added to the numbers on the axis, such as "/s". */
  unit?: string
  format: (value: number) => string
}

/** Lines through the known points. Days without data are bridged, not drawn as zero. */
export function LineChart(props: ChartProps) {
  return (
    <Plot
      {...props}
      place={(index, count, width) => LEFT + (index / Math.max(1, count - 1)) * (width - LEFT - RIGHT)}
    >
      {({ x, y }) =>
        props.series.map(({ name, color, values }) => {
          const points = values.flatMap((value, index) => (value === undefined ? [] : [[x(index), y(value)]]))
          // A line needs two points. The first day of use has only one.
          if (points.length === 1)
            return <circle key={name} fill={color} cx={points[0]![0]} cy={points[0]![1]} r={4} />
          return <polyline key={name} className="chart-line" stroke={color} points={points.join(' ')} />
        })
      }
    </Plot>
  )
}

/** One column for each position. A highlighted one keeps its colour and the others step back. */
export function ColumnChart({ highlight, ...props }: ChartProps & { highlight?: number }) {
  const [series] = props.series
  return (
    <Plot {...props} place={(index, count, width) => LEFT + ((index + 0.5) / count) * (width - LEFT - RIGHT)}>
      {({ x, y, base, step }) => {
        const width = Math.max(1, Math.min(24, step - 2))
        const round = Math.min(4, width / 2)
        return series!.values.map((value, index) => {
          if (!value) return null
          const left = x(index) - width / 2
          const top = Math.min(y(value), base - 1)
          const corner = Math.min(round, base - top)
          return (
            <path
              key={index}
              fill={series!.color}
              opacity={highlight === undefined || highlight === index ? 1 : 0.42}
              d={`M${left} ${base}V${top + corner}q0 ${-corner} ${corner} ${-corner}h${width - 2 * corner}q${corner} 0 ${corner} ${corner}V${base}z`}
            />
          )
        })
      }}
    </Plot>
  )
}

interface PlotProps extends ChartProps {
  place: (index: number, count: number, width: number) => number
  children: (scale: {
    x: (index: number) => number
    y: (value: number) => number
    base: number
    step: number
  }) => ReactNode
}

function Plot({ label, height, positions, marks, series, unit = '', format, place, children }: PlotProps) {
  const box = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(0)
  const [at, setAt] = useState<number>()

  useEffect(() => {
    const observer = new ResizeObserver(([entry]) => setWidth(entry!.contentRect.width))
    observer.observe(box.current!)
    return () => observer.disconnect()
  }, [])

  const count = positions.length
  const base = height - BOTTOM
  const ticks = axisTicks(
    Math.max(...series.flatMap(({ values }) => values.map((value) => value ?? 0))),
    unit,
  )
  const top = ticks.at(-1)!.value
  const x = (index: number): number => place(index, count, width)
  const y = (value: number): number => base - (value / top) * (base - TOP)
  const filled = (index: number): boolean => series.some(({ values }) => values[index] !== undefined)

  const point = (event: PointerEvent<HTMLDivElement>): void => {
    const pointer = event.clientX - event.currentTarget.getBoundingClientRect().left
    let best: number | undefined
    for (let index = 0; index < count; index++) {
      if (!filled(index)) continue
      if (best === undefined || Math.abs(x(index) - pointer) < Math.abs(x(best) - pointer)) best = index
    }
    setAt(best)
  }
  const keyDown = (event: KeyboardEvent): void => {
    const step = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0
    if (!step) return
    event.preventDefault()
    let next = (at ?? (step > 0 ? -1 : count)) + step
    while (next >= 0 && next < count && !filled(next)) next += step
    if (next >= 0 && next < count) setAt(next)
  }

  return (
    <div
      ref={box}
      className="chart"
      style={{ height }}
      role="group"
      aria-label={t('{0}. Use the arrow keys to read values.', label)}
      tabIndex={0}
      onPointerMove={point}
      onPointerLeave={() => setAt(undefined)}
      onBlur={() => setAt(undefined)}
      onKeyDown={keyDown}
    >
      {width > 0 && (
        <svg width={width} height={height} aria-hidden>
          {ticks.map(({ value, label }) => (
            <g key={value}>
              <line className="chart-grid" x1={LEFT} x2={width - RIGHT} y1={y(value)} y2={y(value)} />
              <text className="chart-text" x={LEFT - 8} y={y(value)} dy="0.32em" textAnchor="end">
                {label}
              </text>
            </g>
          ))}
          {marks.map(({ at, label }) => (
            <text key={at} className="chart-text" x={x(at)} y={height - 4} textAnchor={anchorOf(at, count)}>
              {label}
            </text>
          ))}
          {at !== undefined && <line className="chart-cross" x1={x(at)} x2={x(at)} y1={TOP} y2={base} />}
          {children({ x, y, base, step: (width - LEFT - RIGHT) / count })}
          {at !== undefined &&
            series.length > 1 &&
            series.map(({ name, color, values }) =>
              values[at] === undefined ? null : (
                <circle key={name} className="chart-dot" cx={x(at)} cy={y(values[at])} r={4.5} fill={color} />
              ),
            )}
        </svg>
      )}
      {at !== undefined && (
        <div
          className="chart-tip"
          role="status"
          style={x(at) > width / 2 ? { right: width - x(at) + 12 } : { left: x(at) + 12 }}
        >
          <span>{positions[at]}</span>
          {series.map(({ name, color, values }) =>
            values[at] === undefined ? null : (
              <span key={name} className="chart-tip-row">
                {series.length > 1 && <i style={{ background: color }} />}
                <strong>{format(values[at])}</strong>
                {series.length > 1 && name}
              </span>
            ),
          )}
        </div>
      )}
    </div>
  )
}

const anchorOf = (at: number, count: number): 'start' | 'middle' | 'end' =>
  at === 0 ? 'start' : at === count - 1 ? 'end' : 'middle'
