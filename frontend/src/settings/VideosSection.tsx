import { backend } from '../backend'
import type { ToolsStatus } from '../backend/types'
import { QualitySelect } from '../fields/QualitySelect'
import { formatBytes, formatWhen } from '../lib/format'
import { Select } from '../ui/Select'
import { type SectionProps, Setting } from './parts'
import { run } from '../ui/run'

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
      <Setting title="Quality" note="If a video does not have it, Cosmic takes the next lower one.">
        <QualitySelect value={settings.videoQuality} onChange={(videoQuality) => save({ videoQuality })} />
      </Setting>
      <Setting
        title="Your sign-in"
        note={
          <>
            Some videos are only for people who are signed in. Cosmic can use the sign-in of Firefox. Chrome
            and Edge keep theirs locked, but a browser extension can save them as a cookies.txt file.
            {file && <span className="path">{signIn}</span>}
          </>
        }
      >
        <Select
          label="Your sign-in"
          value={file ? 'file' : signIn}
          choices={[
            { value: '', name: 'Not used' },
            { value: 'firefox', name: 'From Firefox' },
            { value: 'file', name: 'From a cookies.txt file' },
          ]}
          onChange={(value) => (value === 'file' ? void pickFile() : save({ signIn: value }))}
        />
      </Setting>
      <Setting title="Video tools" note={toolsNote(tools)}>
        <button
          className="button"
          disabled={tools.installing}
          onClick={() => run(() => backend.installTools())}
        >
          {tools.installing ? 'Working' : tools.ready ? 'Update now' : 'Set up'}
        </button>
      </Setting>
      <p className="settings-none">
        Cosmic never copies videos that are locked with DRM, such as those on Netflix. Download only what you
        are allowed to keep.
      </p>
    </>
  )
}

function toolsNote(tools: ToolsStatus): string {
  if (tools.problem) return tools.problem
  if (tools.installing) {
    return tools.received
      ? `${formatBytes(tools.received)} of ${formatBytes(tools.size)}`
      : 'Looking for the newest version.'
  }
  if (!tools.ready)
    return `yt-dlp, Deno and FFmpeg read pages and join videos. ${formatBytes(tools.size)}, once.`
  const checked = tools.checked ? ` Last checked: ${formatWhen(tools.checked)}.` : ''
  return `Ready. yt-dlp updates itself once a day, because sites change often.${checked}`
}
