import { backend } from '../backend'
import type { ToolsStatus } from '../backend/types'
import { QualitySelect } from '../fields/QualitySelect'
import { formatBytes, formatWhen } from '../lib/format'
import { Select } from '../ui/Select'
import { type SectionProps, Setting } from './parts'
import { run } from '../ui/run'
import { say, t } from '../lib/lang'

export function VideosSection({ settings, tools, save }: SectionProps) {
  const { signIn } = settings
  const file = signIn !== '' && signIn !== 'firefox'
  const pickFile = (): Promise<boolean> =>
    run(async () => {
      const picked = await backend.pickCookies()
      if (picked) await backend.updateSettings({ signIn: picked })
    })
  return (
    <>
      <Setting title={t('Quality')} note={t('If a video does not have it, Cosmic takes the next lower one.')}>
        <QualitySelect value={settings.videoQuality} onChange={(videoQuality) => save({ videoQuality })} />
      </Setting>
      <Setting
        title={t('Your sign-in')}
        note={
          <>
            {t(
              'Some videos are only for people who are signed in. Cosmic can use the sign-in of Firefox. Chrome and Edge keep theirs locked, but a browser extension can save them as a cookies.txt file.',
            )}
            {file && <span className="path">{signIn}</span>}
          </>
        }
      >
        <Select
          label={t('Your sign-in')}
          value={file ? 'file' : signIn}
          choices={[
            { value: '', name: t('Not used') },
            { value: 'firefox', name: t('From Firefox') },
            { value: 'file', name: t('From a cookies.txt file') },
          ]}
          onChange={(value) => (value === 'file' ? void pickFile() : save({ signIn: value }))}
        />
      </Setting>
      <Setting title={t('Video tools')} note={toolsNote(tools)}>
        <button
          className="button"
          disabled={tools.installing}
          onClick={() => run(() => backend.installTools())}
        >
          {tools.installing ? t('Working') : tools.ready ? t('Update now') : t('Set up')}
        </button>
      </Setting>
      <p className="settings-none">
        {t(
          'Cosmic never copies videos that are locked with DRM, such as those on Netflix. Download only what you are allowed to keep.',
        )}
      </p>
    </>
  )
}

function toolsNote(tools: ToolsStatus): string {
  if (tools.problem) return say(tools.problem)
  if (tools.installing) {
    return tools.received
      ? t('{0} of {1}', formatBytes(tools.received), formatBytes(tools.size))
      : t('Looking for the newest version.')
  }
  if (!tools.ready)
    return t('yt-dlp, Deno and FFmpeg read pages and join videos. {0}, once.', formatBytes(tools.size))
  const checked = tools.checked ? ` ${t('Last checked: {0}.', formatWhen(tools.checked))}` : ''
  return t('Ready. yt-dlp updates itself once a day, because sites change often.') + checked
}
