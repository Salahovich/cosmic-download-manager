import { createElement, Fragment, type ReactNode } from 'react'
import { isolate, rtl, template } from '../lib/lang'

/** A translated text with elements in it, such as a key to press. {0} is the first one. */
export const rich = (text: string, ...nodes: ReactNode[]): ReactNode[] => put(template(text, nodes[0]), nodes)

/** The same for a text that depends on a number. */
export const richMany = (count: number, one: string, other: string, ...nodes: ReactNode[]): ReactNode[] =>
  put(template(count === 1 && !rtl ? one : other, count), nodes)

const put = (text: string, nodes: ReactNode[]): ReactNode[] =>
  text.split(/(\{\d\})/).map((part, index) => {
    const node = /^\{\d\}$/.test(part) ? nodes[Number(part[1])] : part
    const isValue = node !== part && (typeof node === 'string' || typeof node === 'number')
    return createElement(Fragment, { key: index }, isValue ? isolate(node) : node)
  })
