import { FileSearch, X } from 'lucide-react'
import { SiteIcon } from '../icons/SiteIcon'
import { formatBytes } from '../lib/format'
import { siteOf } from '../lib/sites'
import { LinkFiles, LinkIcon, LinkOptions, LookInside, NameField, SwapTorrent } from './LinkParts'
import { noteFor, titleFor } from './notes'
import { SiteFiles } from './SiteFiles'
import { optionsOf, type StagedLink } from './staged'
import type { AddFormState } from './useAddForm'
import { t } from '../lib/lang'

interface Props {
  form: AddFormState
  link: StagedLink
}

/** The only link of the form, with all about it. */
export function OneLink({ form, link }: Props) {
  const { act, common, settings, have, search, site, total } = form
  return (
    <>
      <div className="add-one" data-problem={Boolean(link.problem) || undefined}>
        <LinkIcon act={act} link={link} size={52} quality={optionsOf(link, common).quality} />
        {titleFor(link) ? <h3>{titleFor(link)}</h3> : <NameField act={act} link={link} />}
        <p className="add-facts">
          <span title={link.url}>
            <SiteIcon url={link.url} size={14} />
            {siteOf(link.url).name}
          </span>
          <span>{noteFor(link, have)}</span>
          <LookInside act={act} link={link} />
          <SwapTorrent act={act} link={link} />
          <FindFiles form={form} link={link} />
        </p>
        {total > 0 && !search && (
          <span className="add-size">
            {link.info?.video && <small>{t('About {0}', '').trim()}</small>} {formatBytes(total)}
          </span>
        )}
      </div>
      {search && (
        <SiteFiles
          search={search}
          onDepth={(depth) => site.start(link.url, depth)}
          onWithout={site.without}
        />
      )}
      <LinkFiles act={act} link={link} />
      {!search && !link.problem && !link.info?.needsTools && (
        <LinkOptions act={act} link={link} common={common} globalLimit={settings.speedLimit} />
      )}
    </>
  )
}

function FindFiles({ form: { props, search, site }, link }: Props) {
  if (!props.onTakeFiles || !link.info?.page) return null
  return (
    <button
      type="button"
      className="add-look"
      aria-expanded={Boolean(search)}
      onClick={() => (search ? site.leave() : site.start(link.url, 'page'))}
    >
      {search ? <X size={14} aria-hidden /> : <FileSearch size={14} aria-hidden />}
      {search ? t('Only the page itself') : t('Find files on this page')}
    </button>
  )
}
