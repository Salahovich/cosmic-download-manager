import { Select } from './Select'

const CHOICES = [
  { value: 0, name: 'Automatic' },
  ...[1, 2, 4, 8, 16, 32].map((value) => ({
    value,
    name: value === 1 ? '1 connection' : `${value} connections`,
  })),
]

export const ConnectionsSelect = (props: { value: number; onChange: (value: number) => void }) => (
  <Select label="Connections for each file" choices={CHOICES} {...props} />
)
