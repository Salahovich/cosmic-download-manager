import { LoaderCircle, RotateCcw, SlidersHorizontal, X } from 'lucide-react'
import { Checkbox } from '../ui/Checkbox'
import { Shut } from '../ui/Shut'
import {
  LinkFiles,
  LinkIcon,
  LinkOptions,
  type LinkProps,
  LookInside,
  NameField,
  SwapTorrent,
} from './LinkParts'
import { sizeNote, titleFor } from './notes'
import { isUsable, type Options } from './staged'
import { comma, t } from '../lib/lang'

/** One of several links, which can open to show its own options. */
export function LinkLine(props: LinkProps & { isOpen: boolean; note: string }) {
  const { act, link, common, isOpen, note } = props
  const usable = isUsable(link)
  const own = Object.entries(link.own).some(([key, value]) => value !== common[key as keyof Options])
  return (
    <li
      data-open={isOpen || undefined}
      data-off={(usable && !link.chosen) || undefined}
      data-problem={Boolean(link.problem) || undefined}
    >
      <div className="add-row">
        {usable ? (
          <Checkbox
            label={t('Download {0}', link.name)}
            checked={link.chosen}
            onChange={(range) => act.choose(link, range)}
          />
        ) : (
          <span />
        )}
        {/* Options of its own only show in its fields. */}
        <LinkIcon act={act} link={link} size={30} quality={common.quality} />
        {isOpen ? (
          <NameField act={act} link={link} />
        ) : (
          <button
            type="button"
            className="add-title"
            title={link.name}
            onClick={(event) => usable && act.choose(link, event.shiftKey)}
          >
            {titleFor(link) ?? link.name}
          </button>
        )}
        <span className="add-note">{[note, sizeNote(link, common.quality)].filter(Boolean).join(comma)}</span>
        {own && usable && (
          <button
            type="button"
            className="icon-button add-reset"
            aria-label={t('Same options as the others for {0}', link.name)}
            title={t('Same options as the others')}
            onClick={() => act.change(link, { own: {} })}
          >
            <RotateCcw size={14} />
          </button>
        )}
        {usable ? (
          <button
            type="button"
            className="icon-button"
            aria-label={t('Options for {0}', link.name)}
            title={t('Options for this one')}
            aria-expanded={isOpen}
            onClick={(event) => act.open(link, event.currentTarget.closest('li'))}
          >
            <SlidersHorizontal size={15} />
          </button>
        ) : (
          <button
            type="button"
            className="icon-button"
            aria-label={t('Remove {0}', link.name)}
            title={t('Remove')}
            onClick={() => act.remove(link)}
          >
            <X size={15} />
          </button>
        )}
      </div>
      <Shut open={isOpen}>
        {() => (
          <div className="add-own">
            {link.asking && link.info?.video && (
              <p className="note add-asking">
                <LoaderCircle size={14} className="spin" aria-hidden /> {t('Checking its qualities')}
              </p>
            )}
            <LookInside act={act} link={link} />
            <SwapTorrent act={act} link={link} />
            <LinkFiles act={act} link={link} />
            <LinkOptions {...props} />
          </div>
        )}
      </Shut>
    </li>
  )
}
