import { useEffect, useRef, useState } from 'react'

export const HISTORY_SECONDS = 60

/** The total speed for each of the last 60 seconds, oldest first. */
export function useSpeedHistory(speed: number): number[] {
  const [history, setHistory] = useState<number[]>(() => Array(HISTORY_SECONDS).fill(0))
  const latest = useRef(speed)
  latest.current = speed
  useEffect(() => {
    const timer = setInterval(() => setHistory((past) => [...past.slice(1), latest.current]), 1000)
    return () => clearInterval(timer)
  }, [])
  return history
}
