import type { Language } from '../backend/types'
import engine from '../../../internal/lang/ar/engine.json'
import own from '../../../internal/lang/ar/interface.json'

/**
 * The words of the interface. The English text is the key, so English needs no list, and what has no
 * translation yet stays readable. The language is known before anything else runs, and another one
 * begins the page again. So a text can be translated anywhere, also outside of a component.
 */
/** Arabic has up to six forms after a number. */
type Forms = Partial<Record<Intl.LDMLPluralRule, string>> & { other: string }
type Words = Record<string, string | Forms>

const KEPT = 'language'

const system = globalThis.navigator?.language ?? 'en'
const isArabic = (language: Language): boolean =>
  language === 'ar' || (language === 'system' && system.startsWith('ar'))

/** The choice of the last time, because the engine answers later than the page begins. */
export function keptLanguage(): Language {
  try {
    return (localStorage.getItem(KEPT) as Language | null) ?? 'system'
  } catch {
    return 'system'
  }
}

let shown = keptLanguage()

/** Begins the page again only when the displayed language actually changes. */
export function followLanguage(language: Language): void {
  if (language === shown) return
  localStorage.setItem(KEPT, language)
  const same = isArabic(language) === isArabic(shown)
  shown = language
  if (!same) location.reload()
}

export const rtl = isArabic(shown)

/** Without the marks around its values, for a text that is saved. */
export const plain = (text: string): string => text.replace(/[\u2068\u2069]/g, '')

/** Stands between two notes. */
export const comma = rtl ? '، ' : ', '

/** The arrow keys to the next and to the last thing in a line. */
export const [onKey, backKey] = rtl ? ['ArrowLeft', 'ArrowRight'] : ['ArrowRight', 'ArrowLeft']

/** For dates. Arabic ones have the digits 0 to 9, like all other numbers in Cosmic. */
export const locale: string | undefined = rtl
  ? `${system.startsWith('ar') ? system.split('-u-')[0] : 'ar-EG'}-u-nu-latn`
  : system.startsWith('ar')
    ? 'en-GB'
    : undefined

const words: Words = rtl ? own : {}
const engineWords: Words = rtl ? engine : {}
const rules = new Intl.PluralRules('ar')

/** Keeps a name, a number or a link in its own direction, whatever stands next to it. */
export function isolate(value: string | number): string {
  const text = typeof value === 'number' ? value.toLocaleString('en') : value
  // A number stays on one line with its unit.
  return rtl && text ? `\u2068${text.replace(/^([\d.]+) (?=[A-Za-z])/, '$1\u00a0')}\u2069` : text
}

const fill = (text: string, values: (string | number)[]): string =>
  text.replace(/\{(\d)\}/g, (_, index) => isolate(values[index] ?? ''))

const formOf = (forms: string | Forms, count: number): string =>
  typeof forms === 'string' ? forms : (forms[rules.select(count)] ?? forms.other)

/** The translation with its {0} still in it. The number decides which form it has. */
export function template(text: string, count: unknown): string {
  const found = words[text]
  return found ? formOf(found, Number(count) || 0) : text
}

/** Translates a text of the interface. {0} is the first value. */
export const t = (text: string, ...values: (string | number)[]): string =>
  fill(template(text, values[0]), values)

/** Translates a text with a number, which is {0}. */
export function many(count: number, one: string, other: string, ...values: (string | number)[]): string {
  return rtl ? t(other, count, ...values) : fill(count === 1 ? one : other, [count, ...values])
}

/** The texts of the engine with something in them, such as "Could not find {0}." */
const patterns = Object.entries(engineWords)
  .filter(([key]) => /\{\d\}/.test(key))
  .map(([key, forms]) => {
    const order = [...key.matchAll(/\{(\d)\}/g)].map(([, index]) => Number(index))
    const parts = key.split(/\{\d\}/).map((part) => part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
    const having = (value: string): RegExp => new RegExp(`^${parts.join(`(${value})`)}$`, 's')
    // A value rarely has the end of a sentence in it. The name of a file can.
    return { strict: having('(?:(?![.!?…] ).)+?'), loose: having('.+?'), order, forms, length: key.length }
  })
  .sort((a, b) => b.length - a.length)

function find(text: string, how: 'strict' | 'loose'): string | undefined {
  const found = engineWords[text]
  if (found) return formOf(found, 0)
  for (const { order, forms, ...pattern } of patterns) {
    const hit = pattern[how].exec(text)
    if (!hit) continue
    const values: string[] = []
    order.forEach((index, at) => (values[index] = say(hit[at + 1]!)))
    return fill(formOf(forms, Number(values[0])), values)
  }
  return undefined
}

/**
 * Translates what the engine says. It always speaks English, because agents and logs read it too, and
 * because an old failure in the list should follow the language. One text can have several sentences.
 */
export const say = (text: string): string => (rtl && text ? translate(text).text : text)

function translate(text: string): { text: string; known: boolean } {
  const sentences = text.split(/(?<=[.!?…]) /)
  for (const how of ['strict', 'loose'] as const) {
    for (let end = sentences.length; end > 0; end--) {
      const first = find(sentences.slice(0, end).join(' '), how)
      if (first === undefined) continue
      if (end === sentences.length) return { text: first, known: true }
      const rest = translate(sentences.slice(end).join(' '))
      if (rest.known || how === 'loose') return { text: `${first} ${rest.text}`, known: rest.known }
    }
  }
  return { text, known: false }
}
