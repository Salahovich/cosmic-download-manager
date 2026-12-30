// Writes src/icons/agentGlyphs.json: the logos of apps with AI agents, by the names in internal/agent.
// They come from simple-icons (CC0); the logos stay trademarks of their owners. The others get a robot.
import { writeFileSync } from 'node:fs'
import * as simple from 'simple-icons'

const SLUGS = {
  'Claude Code': 'claudecode',
  Claude: 'claude',
  'Claude Desktop': 'claude',
  Cursor: 'cursor',
  'GitHub Copilot': 'githubcopilot',
  'VS Code': 'githubcopilot',
  'VS Code with Copilot': 'githubcopilot',
  'Gemini CLI': 'googlegemini',
}
const bySlug = new Map(Object.values(simple).map((icon) => [icon.slug, icon]))
const glyphs = Object.fromEntries(
  Object.entries(SLUGS).map(([name, slug]) => {
    if (!bySlug.has(slug)) throw new Error(`simple-icons has no ${slug}`)
    return [name, bySlug.get(slug).path]
  }),
)
writeFileSync('src/icons/agentGlyphs.json', `${JSON.stringify(glyphs, null, 1)}\n`)
console.log(Object.keys(glyphs).join(', '))
