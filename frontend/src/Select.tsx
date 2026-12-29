import { Check, ChevronDown } from 'lucide-react'
import { Popover } from './Popover'

interface Props<Value> {
  label: string
  value: Value
  choices: { value: Value; name: string }[]
  onChange: (value: Value) => void
}

/** Shows the current choice, and opens the others in the same kind of menu as the rest of the app. */
export function Select<Value extends string | number>({ label, value, choices, onChange }: Props<Value>) {
  return (
    <Popover
      className="select"
      panelClassName="menu choices"
      label={label}
      title={label}
      role="listbox"
      trigger={
        <>
          <span>{choices.find((choice) => choice.value === value)?.name}</span>
          <ChevronDown size={14} aria-hidden />
        </>
      }
    >
      {(close) =>
        choices.map((choice) => (
          <button
            key={choice.value}
            type="button"
            role="option"
            aria-selected={choice.value === value}
            onClick={() => {
              close()
              if (choice.value !== value) onChange(choice.value)
            }}
          >
            <Check size={15} aria-hidden /> {choice.name}
          </button>
        ))
      }
    </Popover>
  )
}
