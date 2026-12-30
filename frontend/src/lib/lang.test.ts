import { parseSync } from 'rolldown/utils'
import { expect, test } from 'vitest'
import own from '../../../internal/lang/ar/interface.json'

/** Which of its arguments is the key. The forms after a number all belong to the last one. */
const KEY_AT: Record<string, number> = { t: 0, rich: 0, many: 2, richMany: 2 }

interface Node {
  type?: string
  callee?: { name?: string }
  arguments?: { type: string; value?: unknown }[]
}

/** Every text that the interface asks a translation for. */
function textsOf(files: Record<string, string>): { texts: Set<string>; unclear: string[] } {
  const texts = new Set<string>()
  const unclear: string[] = []
  const walk = (node: unknown, file: string): void => {
    if (!node || typeof node !== 'object') return
    const { type, callee, arguments: given } = node as Node
    const at = type === 'CallExpression' ? KEY_AT[callee?.name ?? ''] : undefined
    if (at !== undefined && given) {
      const value = given[at]?.value
      if (typeof value === 'string') texts.add(value)
      else unclear.push(`${file}: ${callee!.name}`)
    }
    for (const part of Object.values(node)) walk(part, file)
  }
  for (const [file, code] of Object.entries(files)) walk(parseSync(file, code).program, file)
  return { texts, unclear }
}

const { texts, unclear } = textsOf(
  import.meta.glob<string>(
    // The last two hand the texts of others on.
    ['../**/*.ts', '../**/*.tsx', '!../**/*.test.*', '!./lang.ts', '!../ui/rich.ts'],
    { query: '?raw', import: 'default', eager: true },
  ),
)
const words = own as Record<string, string | Record<string, string>>

test('every text of the interface is written where it is translated', () => {
  expect(unclear).toEqual([])
})

test('every text of the interface has an Arabic one', () => {
  expect([...texts].filter((text) => !words[text])).toEqual([])
  expect(Object.keys(words).filter((text) => !texts.has(text))).toEqual([])
})

const holes = (text: string): string[] => [...new Set(text.match(/\{\d\}/g))].sort()

test('a translation has all values of the text', () => {
  for (const [text, forms] of Object.entries(words)) {
    // Arabic has a word of its own for one and for two of something.
    if (typeof forms === 'string') expect(holes(forms), text).toEqual(holes(text))
    else {
      const { one, two, ...others } = forms
      for (const form of Object.values(others)) expect(holes(form), text).toEqual(holes(text))
      for (const form of [one, two])
        if (form) expect(holes(text), text).toEqual(expect.arrayContaining(holes(form)))
    }
  }
})
