const CHOICES = [1, 2, 4, 8, 16, 32]

interface Props {
  value: number
  onChange: (value: number) => void
  className?: string
}

export function ConnectionsSelect({ value, onChange, className }: Props) {
  return (
    <select
      className={className}
      aria-label="Connections for each file"
      title="Connections for each file"
      value={value}
      onChange={(event) => onChange(Number(event.target.value))}
    >
      <option value={0}>Automatic</option>
      {CHOICES.map((count) => (
        <option key={count} value={count}>
          {count === 1 ? '1 connection' : `${count} connections`}
        </option>
      ))}
    </select>
  )
}
