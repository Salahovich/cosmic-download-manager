// Writes src/icons/brandGlyphs.json: the logos that src/icons/fileTypes.ts uses for files of one program
// or language. They come from simple-icons (CC0); the logos stay trademarks of their owners.
import { readFileSync, writeFileSync } from 'node:fs'
import * as simple from 'simple-icons'

const SLUGS = { java: 'openjdk', markdown: 'markdown' }
const bySlug = new Map(Object.values(simple).map((icon) => [icon.slug, icon]))
const names = [...readFileSync('src/icons/fileTypes.ts', 'utf8').matchAll(/^(\w+) \| /gm)].map((match) => match[1])
const own = new Set(readFileSync('src/icons/FileIcon.tsx', 'utf8').match(/const GLYPHS[^}]+/)[0].match(/\w+(?=:)/g))

const glyphs = {}
for (const name of new Set(names)) {
  if (own.has(name)) continue
  const icon = bySlug.get(SLUGS[name] ?? name)
  if (!icon) throw new Error(`simple-icons has no ${name}`)
  glyphs[name] = icon.path
}
writeFileSync('src/icons/brandGlyphs.json', `${JSON.stringify(glyphs, null, 1)}\n`)
console.log(Object.keys(glyphs).join(', '))
