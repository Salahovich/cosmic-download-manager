import type { ToolsStatus } from '../backend/types'
import { formatBytes } from '../lib/format'
import { say, t } from '../lib/lang'

/** Shown above links to video sites until the tools for them are there. */
export function VideoSetup({ tools, onInstall }: { tools: ToolsStatus; onInstall: () => void }) {
  const { installing, received, size, problem } = tools
  return (
    <div className="setup" role="status">
      <div>
        <p>
          <strong>{installing ? t('Setting up video sites') : t('Videos need a one-time setup')}</strong>
        </p>
        <p className="note" data-problem={(problem && !installing) || undefined}>
          {installing
            ? t('{0} of {1}', formatBytes(received), formatBytes(size))
            : ((problem && say(problem)) ??
              t(
                'Cosmic gets yt-dlp, Deno and FFmpeg from GitHub. They are free, {0} together.',
                formatBytes(size),
              ))}
        </p>
      </div>
      {installing ? (
        <progress aria-label={t('Setting up video sites')} value={received} max={size} />
      ) : (
        <button type="button" className="button" onClick={onInstall}>
          {problem ? t('Try again') : t('Set up')}
        </button>
      )}
    </div>
  )
}
