const CHOICES = [1, 2, 4, 8, 16, 32]

interface Props {
  /** Undefined when several downloads have different numbers. */
  value: number | undefined
  onChange: (value: number) => void
  className?: string
}

export function ConnectionsSelect({ value, onChange, className }: Props) {
  return (
    <select
      className={className}
      aria-label="Connections for each file"
      title="Connections for each file"
      value={value ?? 'mixed'}
      onChange={(event) => onChange(Number(event.target.value))}
    >
      {value === undefined && (
        <option value="mixed" disabled>
          Different numbers
        </option>
      )}
      <option value={0}>Automatic connections</option>
      {CHOICES.map((count) => (
        <option key={count} value={count}>
          {count === 1 ? '1 connection' : `${count} connections`}
        </option>
      ))}
    </select>
  )
}
