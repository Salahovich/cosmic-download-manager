import type { ToolsStatus } from '../backend/types'
import { formatBytes } from '../lib/format'

/** Shown above links to video sites until the tools for them are there. */
export function VideoSetup({ tools, onInstall }: { tools: ToolsStatus; onInstall: () => void }) {
  const { installing, received, size, problem } = tools
  return (
    <div className="setup" role="status">
      <div>
        <p>
          <strong>{installing ? 'Setting up video sites' : 'Videos need a one-time setup'}</strong>
        </p>
        <p className="note" data-problem={(problem && !installing) || undefined}>
          {installing
            ? `${formatBytes(received)} of ${formatBytes(size)}`
            : (problem ??
              `Cosmic gets yt-dlp, Deno and FFmpeg from GitHub. They are free, ${formatBytes(size)} together.`)}
        </p>
      </div>
      {installing ? (
        <progress aria-label="Setting up video sites" value={received} max={size} />
      ) : (
        <button type="button" className="button" onClick={onInstall}>
          {problem ? 'Try again' : 'Set up'}
        </button>
      )}
    </div>
  )
}
