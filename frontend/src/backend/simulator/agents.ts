import type { AgentApp, AgentsState } from '../types'

const MINUTE = 60_000

/** Made-up apps with AI agents. One of them has used Cosmic already. */
export class Agents {
  state: AgentsState = {
    apps: [
      { id: 'claude-code', name: 'Claude Code', setUp: true, seen: Date.now() - 4 * MINUTE },
      { id: 'claude', name: 'Claude Desktop', setUp: false, seen: 0 },
      { id: 'codex', name: 'Codex', setUp: false, seen: 0 },
      { id: 'cursor', name: 'Cursor', setUp: false, seen: 0 },
      { id: 'copilot', name: 'VS Code with Copilot', setUp: false, seen: 0 },
      { id: 'gemini', name: 'Gemini CLI', setUp: false, seen: 0 },
    ],
    activity: [
      { at: Date.now() - 4 * MINUTE, agent: 'Claude Code', text: 'Asked for 1 download' },
      { at: Date.now() - 5 * MINUTE, agent: 'Claude Code', text: 'Looked at GloVe-6B.zip on huggingface.co' },
      { at: Date.now() - 6 * MINUTE, agent: 'Claude Code', text: 'Looked for files on nlp.stanford.edu' },
    ],
    program: 'C:\\Users\\You\\AppData\\Local\\Programs\\Cosmic\\cosmic-download-manager.exe',
    arguments: ['--mcp'],
  }
  private listeners = new Set<() => void>()

  onChange(listener: () => void): () => void {
    this.listeners.add(listener)
    return () => this.listeners.delete(listener)
  }

  setUp(id: string): void {
    this.change(id, { setUp: true })
    setTimeout(() => this.change(id, { seen: Date.now() }), 6000)
  }

  disconnect(id: string): void {
    this.change(id, { setUp: false, seen: 0 })
  }

  private change(id: string, changes: Partial<AgentApp>): void {
    const apps = this.state.apps.map((one) => (one.id === id ? { ...one, ...changes } : one))
    this.state = { ...this.state, apps }
    for (const listener of this.listeners) listener()
  }
}
