import { Plug } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { backend } from '../backend'
import type { AgentApp, AgentsState } from '../backend/types'
import { AgentIcon } from '../icons/AgentIcon'
import { formatWhen } from '../lib/format'
import { CopyLine } from '../ui/CopyLine'
import { Dialog } from '../ui/Dialog'
import { run } from '../ui/run'
import { settingsCache } from './cache'
import { type SectionProps, Segments, Setting, Switch } from './parts'
import { say, t } from '../lib/lang'

/** What is known about AI agents, up to date while they do something. */
function useAgents(): { state?: AgentsState; look: () => void } {
  const [state, setState] = useState<AgentsState | undefined>(settingsCache.agents)
  const look = useCallback(
    () =>
      void backend.agents().then((found) => {
        settingsCache.agents = found
        setState(found)
      }),
    [],
  )
  useEffect(() => {
    look()
    // Another program may have changed the settings of an app.
    window.addEventListener('focus', look)
    const stop = backend.onAgents(look)
    return () => {
      window.removeEventListener('focus', look)
      stop()
    }
  }, [look])
  return { state, look }
}

function statusOf({ name, setUp, seen }: AgentApp): string {
  if (!setUp) return t('Not connected.')
  if (seen) return t('Connected. Last used: {0}.', formatWhen(seen))
  return t('Added. Start {0} again, then ask it to download something.', name)
}

const CHOICES = { ask: t('Ask me'), start: t('Start it'), off: t('Refuse') }

export function AgentsSection({ settings, save }: SectionProps) {
  const { state, look } = useAgents()
  const [helping, setHelping] = useState(false)
  /** The app that is busy with its settings. Some need a few seconds. */
  const [busy, setBusy] = useState<string>()

  const change = (id: string, work: () => Promise<void>): void => {
    setBusy(id)
    void run(work).then(() => {
      setBusy(undefined)
      look()
    })
  }

  return (
    <>
      <p className="note">
        {t(
          'Agents in these apps can download files with Cosmic for you. You see each of their downloads in the list, with the name of the agent.',
        )}
      </p>
      {state && (
        <>
          {state.apps.map((app) => (
            <div key={app.id} className="browser">
              <AgentIcon name={app.name} size={28} />
              <div>
                <h3>{app.name}</h3>
                <p>{statusOf(app)}</p>
              </div>
              <div className="browser-actions">
                {app.setUp ? (
                  <button
                    className="button button-quiet"
                    aria-label={t('Disconnect {0}', app.name)}
                    disabled={busy !== undefined}
                    onClick={() => change(app.id, () => backend.disconnectAgent(app.id))}
                  >
                    {t('Disconnect')}
                  </button>
                ) : (
                  <button
                    className="button"
                    aria-label={t('Set up {0}', app.name)}
                    disabled={busy !== undefined}
                    onClick={() => change(app.id, () => backend.setUpAgent(app.id))}
                  >
                    {busy === app.id ? t('Setting up…') : t('Set up')}
                  </button>
                )}
              </div>
            </div>
          ))}
          <div className="browser">
            <Plug aria-hidden />
            <div>
              <h3>{t('Another app')}</h3>
              <p>{t('Any app that can use MCP servers.')}</p>
            </div>
            <div className="browser-actions">
              <button className="button" onClick={() => setHelping(true)}>
                {t('Show steps')}
              </button>
            </div>
          </div>
          <Setting
            title={t('When an agent wants a download')}
            note={t(
              'Even with “Start it”, Cosmic asks you about another folder than yours, and about your first torrent.',
            )}
          >
            <Segments
              label={t('When an agent wants a download')}
              options={CHOICES}
              value={settings.agents}
              onChange={(agents) => save({ agents })}
            />
          </Setting>
          <Setting
            title={t('Show agents all downloads')}
            note={t('Without it, they only see and change those that an agent has asked for.')}
          >
            <Switch
              label={t('Show agents all downloads')}
              checked={settings.agentsSeeAll}
              onChange={(agentsSeeAll) => save({ agentsSeeAll })}
            />
          </Setting>
          <section className="settings-group">
            <h3>{t('What agents did')}</h3>
            {state.activity.length ? (
              <ul className="agent-log">
                {state.activity.map(({ at, agent, text }) => (
                  <li key={`${at} ${text}`}>
                    <AgentIcon name={agent} size={16} />
                    <span title={say(text)}>
                      <strong>{agent}</strong> {say(text)}
                    </span>
                    <time>{formatWhen(at)}</time>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="note">{t('Nothing since Cosmic was opened.')}</p>
            )}
          </section>
          <p className="settings-none">
            {t(
              'An agent cannot open files, delete finished ones, or see your sign-ins. It gets no file that the security check calls dangerous.',
            )}
          </p>
        </>
      )}
      {helping && state && <OtherSteps state={state} onClose={() => setHelping(false)} />}
    </>
  )
}

/** What the person has to write into an app that Cosmic does not know. */
function OtherSteps({ state, onClose }: { state: AgentsState; onClose: () => void }) {
  const { program, arguments: args } = state
  const server = { command: program, args }
  return (
    <Dialog title={t('Connect another app')} onClose={onClose}>
      {(close) => (
        <>
          <ol className="steps">
            <li>
              <p>{t('Open the MCP servers in the settings of the app, and add one of the type stdio.')}</p>
            </li>
            <li>
              <p>{t('If it asks for a command, use this one.')}</p>
              <CopyLine text={`"${program}" ${args.join(' ')}`} label={t('Copy the command')} />
            </li>
            <li>
              <p>{t('If its settings are a JSON file, use this instead.')}</p>
              <CopyLine
                text={JSON.stringify({ mcpServers: { cosmic: server } }, null, 2)}
                shown={JSON.stringify({ mcpServers: { cosmic: server } })}
                label={t('Copy the settings')}
              />
            </li>
            <li>
              <p>{t('Start the app again, and ask its agent to download something.')}</p>
            </li>
          </ol>
          <div className="dialog-actions">
            <button className="button button-primary" onClick={close}>
              {t('Done')}
            </button>
          </div>
        </>
      )}
    </Dialog>
  )
}
