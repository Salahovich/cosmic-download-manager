/** Shows which one it is, in a list that may be long. */
export function lightUp(line: HTMLElement | null): void {
  if (!line) return
  line.scrollIntoView({ block: 'center' })
  const light = (edge: string, wash: string): string =>
    `inset 0 0 0 1.5px ${edge}, inset 0 0 0 100vmax ${wash}`
  const [on, off] = [light('var(--accent)', 'var(--accent-wash)'), light('transparent', 'transparent')]
  line.animate(
    [
      { boxShadow: off },
      { boxShadow: on, offset: 0.08 },
      { boxShadow: on, offset: 0.7, easing: 'ease-in-out' },
      { boxShadow: off },
    ],
    2800,
  )
}
