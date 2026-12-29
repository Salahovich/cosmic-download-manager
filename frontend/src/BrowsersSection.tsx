import { Check, CircleCheck, Copy, FolderOpen, Globe, LoaderCircle } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import type { Run } from './App'
import { backend } from './backend'
import type { Browser } from './backend/types'
import { Dialog } from './Dialog'
import { folderName, formatWhen } from './format'
import { type SectionProps, Setting, Switch } from './SettingsPage'

/** Which browsers there are, up to date while their extensions speak. */
function useBrowsers(): { browsers?: Browser[]; look: () => void } {
  const [browsers, setBrowsers] = useState<Browser[]>()
  const look = useCallback(() => void backend.browsers().then(setBrowsers), [])
  useEffect(() => {
    look()
    return backend.onBrowsers(look)
  }, [look])
  return { browsers, look }
}

function statusOf({ setUp, seen }: Browser): string {
  if (!setUp) return 'Not connected.'
  return seen ? `Connected. Last used: ${formatWhen(seen)}.` : 'Waiting for the extension.'
}

export function BrowsersSection({ settings, save, run }: SectionProps) {
  const { browsers, look } = useBrowsers()
  const [helping, setHelping] = useState<string>()
  const helped = browsers?.find(({ id }) => id === helping)

  const setUp = (id: string): void => {
    void run(() => backend.setUpBrowser(id)).then((worked) => {
      if (worked) setHelping(id)
      look()
    })
  }

  return (
    <>
      <p className="note">
        The extension hands downloads from your browser to Cosmic. A right click on a link, a picture or a
        page with a video does the same.
      </p>
      {browsers?.map((browser) => (
        <div key={browser.id} className="browser">
          {browser.icon ? <img src={browser.icon} alt="" /> : <Globe aria-hidden />}
          <div>
            <h3>{browser.name}</h3>
            <p>{statusOf(browser)}</p>
          </div>
          <div className="browser-actions">
            {browser.setUp && (
              <button
                className="button button-quiet"
                aria-label={`Disconnect ${browser.name}`}
                onClick={() => void run(() => backend.disconnectBrowser(browser.id)).then(look)}
              >
                Disconnect
              </button>
            )}
            <button
              className="button"
              aria-label={`${browser.setUp ? 'Show the steps for' : 'Set up'} ${browser.name}`}
              onClick={() => (browser.setUp ? setHelping(browser.id) : setUp(browser.id))}
            >
              {browser.setUp ? 'Show steps' : 'Set up'}
            </button>
          </div>
        </div>
      ))}
      {browsers?.length === 0 && (
        <p className="settings-none">
          Cosmic found no browser it can work with. It knows Chrome, Edge, Firefox, Opera, Opera GX, Brave,
          Vivaldi, Chromium, LibreWolf, Waterfox, Zen and Floorp.
        </p>
      )}
      <Setting
        title="Ask before downloading"
        note="Shows the new download first, so you can choose its name, folder and time. Without it, files start at once."
      >
        <Switch
          label="Ask before downloading from a browser"
          checked={settings.askBrowserLinks}
          onChange={(askBrowserLinks) => save({ askBrowserLinks })}
        />
      </Setting>
      <Setting
        title="Small window"
        note="Shows a download from a browser in a window of its own, from the first question to the finished file."
      >
        <Switch
          label="Small window for downloads from a browser"
          checked={settings.smallWindow}
          onChange={(smallWindow) => save({ smallWindow })}
        />
      </Setting>
      <p className="settings-none">
        With a link, the extension sends the cookies of its website, so files that need your sign-in work too.
        Cosmic keeps them locked on this computer, shows them only to that website, and deletes them when the
        download is finished.
      </p>
      {helped && <BrowserSteps browser={helped} run={run} onClose={() => setHelping(undefined)} />}
    </>
  )
}

/**
 * These ask where to save a file before they tell the extension about it, so
 * that comes before Cosmic unless the person turns it off.
 */
const ASKS_FIRST: Record<string, string> = {
  vivaldi: 'At the next download, tick “Always Save Files to Default Download Location” and press Save.',
  librewolf: 'In its settings, under Downloads, turn off “Ask where to save files before downloading”.',
}

/** What the person has to do in the browser, because no program may do it for them. */
function BrowserSteps({ browser, run, onClose }: { browser: Browser; run: Run; onClose: () => void }) {
  const { id, name, page, extension, seen, firefox } = browser
  return (
    <Dialog title={`Connect ${name}`} onClose={onClose}>
      {(close) => (
        <>
          <ol className="steps">
            <li>
              <p>Open this address in {name}.</p>
              <CopyLine text={page} name="address" />
            </li>
            {!firefox && (
              <li>
                <p>Turn on Developer mode.</p>
                <p className="note">
                  {id === 'edge'
                    ? 'The switch is in the list on the left.'
                    : 'The switch is at the top right.'}
                </p>
              </li>
            )}
            <li>
              <p>
                {firefox
                  ? 'Press Load Temporary Add-on and open this file.'
                  : 'Press Load unpacked and open this folder.'}
              </p>
              <CopyLine text={extension} name={firefox ? 'file' : 'folder'}>
                <button
                  type="button"
                  className="icon-button"
                  aria-label="Show in folder"
                  title="Show in folder"
                  onClick={() => void run(() => backend.showExtension(id))}
                >
                  <FolderOpen size={16} />
                </button>
              </CopyLine>
              {!firefox && (
                <p className="note">If it is there already, click Cosmic in the toolbar of {name} once.</p>
              )}
              {firefox && (
                <p className="note">
                  {name} forgets the extension when you close it. That changes once the extension is in the
                  add-on store of Firefox.
                </p>
              )}
            </li>
            {ASKS_FIRST[id] && (
              <li>
                <p>{ASKS_FIRST[id]}</p>
                <p className="note">Otherwise {name} asks where to save each file before Cosmic gets it.</p>
              </li>
            )}
          </ol>
          <div className="dialog-actions">
            <p className="connected" role="status" data-done={seen > 0 || undefined}>
              {seen ? <CircleCheck size={18} /> : <LoaderCircle size={18} className="spin" />}
              {seen ? `${name} is connected` : `Waiting for ${name}`}
            </p>
            <button className={seen ? 'button button-primary' : 'button'} onClick={close}>
              {seen ? 'Done' : 'Close'}
            </button>
          </div>
        </>
      )}
    </Dialog>
  )
}

function CopyLine({ text, name, children }: { text: string; name: string; children?: React.ReactNode }) {
  const [copied, setCopied] = useState(false)
  useEffect(() => {
    if (!copied) return
    const timer = setTimeout(() => setCopied(false), 1600)
    return () => clearTimeout(timer)
  }, [copied])
  const label = copied ? 'Copied' : `Copy the ${name}`
  return (
    <div className="copy-line">
      <code title={text}>{name === 'address' ? text : folderName(text)}</code>
      <button
        type="button"
        className="icon-button"
        aria-label={label}
        title={label}
        onClick={() => void navigator.clipboard.writeText(text).then(() => setCopied(true))}
      >
        {copied ? <Check size={16} /> : <Copy size={16} />}
      </button>
      {children}
    </div>
  )
}
