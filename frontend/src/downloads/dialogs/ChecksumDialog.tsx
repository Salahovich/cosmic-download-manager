import { LoaderCircle, ShieldAlert, ShieldCheck } from 'lucide-react'
import { useEffect, useState } from 'react'
import { backend } from '../../backend'
import type { Checksum, Download } from '../../backend/types'
import { findChecksum } from '../../lib/checksum'
import { CopyLine } from '../../ui/CopyLine'
import { Dialog } from '../../ui/Dialog'
import { say, t } from '../../lib/lang'

/** Shows the checksum of a finished file, and compares it with the one from a website. */
export function ChecksumDialog({ download, onClose }: { download: Download; onClose: () => void }) {
  const { id, name } = download
  const [text, setText] = useState(download.checksum ?? '')
  const [result, setResult] = useState<Checksum>()
  const [problem, setProblem] = useState<string>()
  const wanted = findChecksum(text)
  const expected = wanted?.value ?? ''
  // Without one to compare with, it shows the usual kind.
  const kind = wanted?.kind ?? 'SHA-256'

  useEffect(() => {
    let current = true
    setProblem(undefined)
    setResult((old) => (old?.name === kind ? { ...old, verdict: undefined } : undefined))
    backend.checksum(id, expected).then(
      (result) => current && setResult(result),
      (reason: Error) => current && setProblem(reason.message),
    )
    return () => void (current = false)
  }, [id, kind, expected])

  const verdict = expected ? result?.verdict : undefined
  return (
    <Dialog title={t('Checksum')} className="dialog-checksum" onClose={onClose}>
      {(close) => (
        <div className="fields">
          <p className="note">
            {t(
              'The checksum of a file is like its fingerprint. If it is the same as on the website, {0} is complete and nobody changed it.',
              name,
            )}
          </p>
          <label className="field">
            {t('From the website')}
            <input
              value={text}
              data-focus
              spellCheck={false}
              autoComplete="off"
              placeholder={t('Paste the checksum here')}
              onChange={(event) => setText(event.target.value)}
            />
            {text.trim() && !wanted && (
              <span className="field-error">
                {t('This is not a checksum. Cosmic knows MD5, SHA-1, SHA-256, SHA-384 and SHA-512.')}
              </span>
            )}
          </label>
          <div className="field">
            {t('Your file, {0}', kind)}
            {result ? (
              <CopyLine text={result.value} label={t('Copy the checksum')} />
            ) : (
              <div className="copy-line">
                {!problem && <LoaderCircle size={15} className="spin" aria-hidden />}
                <code>{problem ? say(problem) : t('Reading the file')}</code>
              </div>
            )}
          </div>
          <div className="dialog-actions">
            <p className="connected verdict" role="status" data-verdict={verdict}>
              {verdict === 'matches' ? (
                <ShieldCheck size={18} aria-hidden />
              ) : verdict === 'differs' ? (
                <ShieldAlert size={18} aria-hidden />
              ) : null}
              {verdict === 'matches'
                ? t('They are the same')
                : verdict === 'differs'
                  ? t('They differ. Do not open this file.')
                  : ''}
            </p>
            <button className="button" onClick={close}>
              {t('Close')}
            </button>
          </div>
        </div>
      )}
    </Dialog>
  )
}
