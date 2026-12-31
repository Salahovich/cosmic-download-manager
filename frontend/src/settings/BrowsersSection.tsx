import { CircleCheck, FolderOpen, Globe, LoaderCircle } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { run } from '../ui/run'
import { backend } from '../backend'
import type { Browser } from '../backend/types'
import { CopyLine } from '../ui/CopyLine'
import { Dialog } from '../ui/Dialog'
import { folderName, formatWhen } from '../lib/format'
import { settingsCache } from './cache'
import { type SectionProps, Setting, Switch } from './parts'
import { t } from '../lib/lang'

/** Which browsers there are, up to date while their extensions speak. */
function useBrowsers(): { browsers?: Browser[]; look: () => void } {
  const [browsers, setBrowsers] = useState<Browser[] | undefined>(settingsCache.browsers)
  const look = useCallback(
    () =>
      void backend.browsers().then((found) => {
        settingsCache.browsers = found
        setBrowsers(found)
      }),
    [],
  )
  useEffect(() => {
    look()
    return backend.onBrowsers(look)
  }, [look])
  return { browsers, look }
}

function statusOf({ setUp, seen }: Browser): string {
  if (!setUp) return t('Not connected.')
  return seen ? t('Connected. Last used: {0}.', formatWhen(seen)) : t('Waiting for the extension.')
}

export function BrowsersSection({ settings, save }: SectionProps) {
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
        {t(
          'The extension hands downloads from your browser to Cosmic. A right click on a link, a picture or a page with a video does the same.',
        )}
      </p>
      {browsers && (
        <>
          {browsers.map((browser) => (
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
                    aria-label={t('Disconnect {0}', browser.name)}
                    onClick={() => void run(() => backend.disconnectBrowser(browser.id)).then(look)}
                  >
                    {t('Disconnect')}
                  </button>
                )}
                <button
                  className="button"
                  aria-label={
                    browser.setUp ? t('Show the steps for {0}', browser.name) : t('Set up {0}', browser.name)
                  }
                  onClick={() => (browser.setUp ? setHelping(browser.id) : setUp(browser.id))}
                >
                  {browser.setUp ? t('Show steps') : t('Set up')}
                </button>
              </div>
            </div>
          ))}
          {browsers.length === 0 && (
            <p className="settings-none">
              {t(
                'Cosmic found no browser it can work with. It knows Chrome, Edge, Firefox, Opera, Opera GX, Brave, Vivaldi, Chromium, LibreWolf, Waterfox, Zen and Floorp.',
              )}
            </p>
          )}
          <Setting
            title={t('Ask before downloading')}
            note={t(
              'Shows the new download first, so you can choose its name, folder and time. Without it, files start at once.',
            )}
          >
            <Switch
              label={t('Ask before downloading from a browser')}
              checked={settings.askBrowserLinks}
              onChange={(askBrowserLinks) => save({ askBrowserLinks })}
            />
          </Setting>
          <Setting
            title={t('Small window')}
            note={t(
              'Shows a download from a browser in a window of its own, from the first question to the finished file.',
            )}
          >
            <Switch
              label={t('Small window for downloads from a browser')}
              checked={settings.smallWindow}
              onChange={(smallWindow) => save({ smallWindow })}
            />
          </Setting>
          <p className="settings-none">
            {t(
              'With a link, the extension sends the cookies of its website, so files that need your sign-in work too. Cosmic keeps them locked on this computer, shows them only to that website, and deletes them when the download is finished.',
            )}
          </p>
        </>
      )}
      {helped && <BrowserSteps browser={helped} onClose={() => setHelping(undefined)} />}
    </>
  )
}

/**
 * These ask where to save a file before they tell the extension about it, so
 * that comes before Cosmic unless the person turns it off.
 */
const ASKS_FIRST: Record<string, string> = {
  vivaldi: t('At the next download, tick “Always Save Files to Default Download Location” and press Save.'),
  librewolf: t('In its settings, under Downloads, turn off “Ask where to save files before downloading”.'),
}

/** What the person has to do in the browser, because no program may do it for them. */
function BrowserSteps({ browser, onClose }: { browser: Browser; onClose: () => void }) {
  const { id, name, page, extension, seen, firefox } = browser
  return (
    <Dialog title={t('Connect {0}', name)} onClose={onClose}>
      {(close) => (
        <>
          <ol className="steps">
            <li>
              <p>{t('Open this address in {0}.', name)}</p>
              <CopyLine text={page} label={t('Copy the address')} />
            </li>
            {!firefox && (
              <li>
                <p>{t('Turn on Developer mode.')}</p>
                <p className="note">
                  {id === 'edge'
                    ? t('The switch is in the list on the left.')
                    : t('The switch is at the top right.')}
                </p>
              </li>
            )}
            <li>
              <p>
                {firefox
                  ? t('Press Load Temporary Add-on and open this file.')
                  : t('Press Load unpacked and open this folder.')}
              </p>
              <CopyLine
                text={extension}
                shown={folderName(extension)}
                label={firefox ? t('Copy the file') : t('Copy the folder')}
              >
                <button
                  type="button"
                  className="icon-button"
                  aria-label={t('Show in folder')}
                  title={t('Show in folder')}
                  onClick={() => void run(() => backend.showExtension(id))}
                >
                  <FolderOpen size={16} />
                </button>
              </CopyLine>
              {!firefox && (
                <p className="note">
                  {t('If it is there already, click Cosmic in the toolbar of {0} once.', name)}
                </p>
              )}
              {firefox && (
                <p className="note">
                  {t(
                    '{0} forgets the extension when you close it. That changes once the extension is in the add-on store of Firefox.',
                    name,
                  )}
                </p>
              )}
            </li>
            {ASKS_FIRST[id] && (
              <li>
                <p>{ASKS_FIRST[id]}</p>
                <p className="note">
                  {t('Otherwise {0} asks where to save each file before Cosmic gets it.', name)}
                </p>
              </li>
            )}
          </ol>
          <div className="dialog-actions">
            <p className="connected" role="status" data-done={seen > 0 || undefined}>
              {seen ? <CircleCheck size={18} /> : <LoaderCircle size={18} className="spin" />}
              {seen ? t('{0} is connected', name) : t('Waiting for {0}', name)}
            </p>
            <button className={seen ? 'button button-primary' : 'button'} onClick={close}>
              {seen ? t('Done') : t('Close')}
            </button>
          </div>
        </>
      )}
    </Dialog>
  )
}
