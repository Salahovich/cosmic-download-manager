import { type FormEvent, useState } from 'react'
import { run } from '../ui/run'
import { backend } from '../backend'
import type { Settings } from '../backend/types'
import { t } from '../lib/lang'

/** The address of a proxy, and the name and password some of them want. */
export function ProxyFields({ settings }: { settings: Settings }) {
  const { proxyAddress, proxyUser, proxyPassword } = settings
  const saved = { proxyAddress, proxyUser, proxyPassword }
  const [draft, setDraft] = useState(saved)
  const changed = (Object.keys(saved) as (keyof typeof saved)[]).some((key) => saved[key] !== draft[key])
  const field = (key: keyof typeof saved) => ({
    value: draft[key],
    spellCheck: false,
    autoComplete: 'off',
    onChange: (event: { target: HTMLInputElement }) => setDraft({ ...draft, [key]: event.target.value }),
  })
  const save = (event: FormEvent): void => {
    event.preventDefault()
    void run(() => backend.updateSettings({ ...draft, proxyAddress: draft.proxyAddress.trim() }))
  }
  return (
    <form className="settings-group proxy" onSubmit={save}>
      <label className="field">
        {t('Address')}
        <input {...field('proxyAddress')} placeholder="proxy.example.com:8080 or socks5://127.0.0.1:1080" />
      </label>
      <label className="field">
        {t('Name')}
        <input {...field('proxyUser')} placeholder={t('Only if it wants one')} />
      </label>
      <label className="field">
        {t('Password')}
        <input type="password" {...field('proxyPassword')} autoComplete="new-password" />
      </label>
      <button className="button" disabled={!changed}>
        {changed || !proxyAddress ? t('Save') : t('Saved')}
      </button>
    </form>
  )
}
