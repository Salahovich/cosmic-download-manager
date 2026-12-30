export const KB = 1024
export const MB = 1024 * KB
export const GB = 1024 * MB

let lastId = 0
export const nextId = (letter = 'd'): string => `${letter}${++lastId}`

export const random = (from: number, to: number): number => from + Math.random() * (to - from)

/** The time that a real answer would take, in milliseconds. */
export const pause = (time: number) => new Promise((resolve) => setTimeout(resolve, time))
