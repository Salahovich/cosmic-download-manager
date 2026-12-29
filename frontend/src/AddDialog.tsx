import {
  AlarmClock,
  ArrowDown,
  Group as GroupIcon,
  Link2,
  ListChecks,
  ListOrdered,
  ListPlus,
  LoaderCircle,
  RotateCcw,
  SlidersHorizontal,
  X,
} from 'lucide-react'
import {
  type ChangeEvent,
  type ClipboardEvent,
  type FormEvent,
  type KeyboardEvent,
  useEffect,
  useRef,
  useState,
} from 'react'
import type { Download, NewDownload, QualityId, Settings, ToolsStatus } from './backend/types'
import { Checkbox } from './Checkbox'
import { Dialog, type DialogControl } from './Dialog'
import { FileIcon } from './FileIcon'
import { formatBytes, formatClock } from './format'
import { findLinks } from './links'
import { MOVE, still } from './motion'
import { OptionFields } from './OptionFields'
import { Popover } from './Popover'
import { qualitiesOf } from './quality'
import { Shut } from './Shut'
import { SiteIcon } from './SiteIcon'
import { siteOf } from './sites'
import { SnoozePicker } from './SnoozePicker'
import {
  fileOf,
  isUsable,
  isWaiting,
  type Options,
  optionsOf,
  sizeOf,
  type StagedLink,
  suggestGroup,
  toDownload,
} from './staged'
import { SwipeField } from './SwipeField'
import { complain, forgive } from './Toast'
import { VideoSetup } from './VideoSetup'
import { formatSoon } from './waiting'

interface Props {
  staged: StagedLink[]
  notice?: string
  downloads: Download[]
  settings: Settings
  tools: ToolsStatus
  onInstallTools: () => void
  onStage: (urls: string[]) => void
  onChange: (urls: string[], changes: Partial<StagedLink>) => void
  onUnstage: (url: string) => void
  /** The person opened the options of one link. */
  onOpen: (link: StagedLink) => void
  onPickFolder: (current: string) => Promise<string | undefined>
  /** Resolves to where the new downloads are in the window, or to nothing when it failed. */
  onDownload: (downloads: NewDownload[], group?: string) => Promise<HTMLElement[] | undefined>
  onClose: () => void
}

const NOTHING: Download[] = []
const NOT_A_LINK = 'That is not a web link. Links start with http:// or https://.'
/** A line of the list with the gap after it, and the least and most height of all of them together. */
const [LINE, LEAST, MOST] = [48, 190, 460]
/** Long enough to see the arrow of the button drop. */
const DROP = 140
const wait = (time: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, time))

const titleOf = (staged: StagedLink[]): string => {
  const list = staged[0]?.list
  if (staged.length < 2) return 'New download'
  return list && staged.every((link) => link.list === list) ? list : 'New downloads'
}

/** Everything about new downloads: paste links, pick from a list, choose the options. */
export function AddDialog(props: Props) {
  const { staged, notice, settings, onChange } = props
  const [text, setText] = useState('')
  const [badText, setBadText] = useState(false)
  /** The person asked for the box for one more link. */
  const [adding, setAdding] = useState(false)
  const [common, setCommon] = useState<Options>({
    folder: settings.folder,
    connections: settings.connections,
    speedLimit: null,
    quality: settings.videoQuality,
  })
  const [opened, setOpened] = useState<string>()
  const [together, setTogether] = useState(true)
  /** Undefined until the person types one. */
  const [groupName, setGroupName] = useState<string>()
  /** Waits until nothing else runs. */
  const [queued, setQueued] = useState(false)
  const [startAt, setStartAt] = useState<number>()
  const [sending, setSending] = useState(false)
  // What was just added does not count as there already while the dialog closes.
  const downloads = sending ? NOTHING : props.downloads
  const last = useRef<string>(undefined)
  const dialog = useRef<DialogControl>(null)

  const only = staged.length === 1 ? staged[0] : undefined
  const possible = staged.filter(isUsable)
  const chosen = possible.filter((link) => link.chosen || link === only)
  const videos = possible.filter((link) => link.info?.video)
  const reading = chosen.some(isWaiting)
  const group = groupName ?? (chosen.length ? suggestGroup(chosen) : '')
  const sizes = chosen.map((link) => sizeOf(link, optionsOf(link, common).quality))

  // Enter starts the download as soon as there is something to start.
  const send = useRef<HTMLButtonElement>(null)
  const ready = chosen.length > 0 && !reading
  useEffect(() => {
    if (ready && document.activeElement?.matches('dialog, body')) send.current?.focus()
  }, [ready, adding])

  const linkBox = useRef<HTMLInputElement>(null)
  const grouped = together && chosen.length > 1
  const total = sizes.every((size) => size !== undefined)
    ? sizes.reduce<number>((sum, size) => sum + size!, 0)
    : 0

  const write = (value: string): void => {
    setText(value)
    setBadText(false)
  }
  const setLinking = (open: boolean): void => {
    write('')
    if (!open) linkBox.current?.blur()
    setAdding(open)
  }

  const stageText = (value: string): boolean => {
    const links = findLinks(value)
    if (links.length === 0) {
      setBadText(true)
      if (staged.length) complain(NOT_A_LINK)
      return false
    }
    if (badText) forgive()
    props.onStage(links)
    setLinking(false)
    return true
  }

  const submit = async (event: FormEvent): Promise<void> => {
    event.preventDefault()
    if (text.trim()) return void stageText(text)
    if (chosen.length === 0 || reading || sending) return
    setSending(true)
    const [added] = await Promise.all([
      props.onDownload(
        chosen.map((link) => ({ ...toDownload(link, common), startAt, oneByOne: queued })),
        grouped ? group : undefined,
      ),
      wait(still.matches ? 0 : DROP),
    ])
    if (added) dialog.current?.closeInto(added)
    else setSending(false)
  }

  const paste = (event: ClipboardEvent): void => {
    const pasted = event.clipboardData.getData('text')
    if (findLinks(pasted).length === 0) return
    event.preventDefault()
    stageText(pasted)
  }

  const keyDown = (event: KeyboardEvent<HTMLInputElement>): void => {
    if (event.key === 'Escape' && staged.length > 0) {
      // Closes only the box, not the dialog.
      event.preventDefault()
      setLinking(false)
      return
    }
    if (event.key !== 'Enter' || event.nativeEvent.isComposing) return
    event.preventDefault()
    if (text.trim()) stageText(text)
  }

  /** With range, does the same to everything between the last box and this one. */
  const choose = (link: StagedLink, range: boolean): void => {
    const urls = possible.map(({ url }) => url)
    const from = range && last.current ? urls.indexOf(last.current) : -1
    const to = urls.indexOf(link.url)
    last.current = link.url
    onChange(from < 0 ? [link.url] : urls.slice(Math.min(from, to), Math.max(from, to) + 1), {
      chosen: !link.chosen,
    })
  }

  const open = (link: StagedLink, line: Element | null): void => {
    setOpened(opened === link.url ? undefined : link.url)
    if (opened === link.url) return
    props.onOpen(link)
    // The list follows its lower edge while it opens.
    const end = performance.now() + MOVE.duration + 60
    const follow = (now: number): void => {
      line?.scrollIntoView({ block: 'nearest' })
      if (now < end) requestAnimationFrame(follow)
    }
    requestAnimationFrame(follow)
  }

  /** For the field of the first links, and for the one of more links. */
  const linkField = {
    ref: linkBox,
    value: text,
    'aria-invalid': badText || undefined,
    onChange: (event: ChangeEvent<HTMLInputElement>) => write(event.target.value),
    onPaste: paste,
    onKeyDown: keyDown,
  }

  const fields = (link: StagedLink) => (
    <OptionFields
      options={optionsOf(link, common)}
      globalLimit={settings.speedLimit}
      qualities={link.info?.video ? qualitiesOf([link.info]) : undefined}
      onChange={(changes) => onChange([link.url], { own: { ...link.own, ...changes } })}
      onPickFolder={props.onPickFolder}
    />
  )

  const nameField = (link: StagedLink) => (
    <input
      className="add-name"
      aria-label="File name"
      value={link.name}
      spellCheck={false}
      onChange={(event) => onChange([link.url], { name: event.target.value, renamed: true })}
    />
  )

  /** Until a page is read, its site is the best name for it. */
  const titleFor = (link: StagedLink): string | undefined =>
    isWaiting(link) || link.info?.needsTools ? siteOf(link.url).name : undefined

  const icon = (link: StagedLink, size: number, quality: QualityId) => (
    <span
      className="add-icon"
      data-flies={chosen.includes(link) || undefined}
      data-waiting={(!link.info && !link.problem) || undefined}
    >
      <FileIcon {...fileOf(link, quality)} size={size} />
    </span>
  )

  const verb = startAt ? 'Snooze' : queued ? 'Queue' : 'Download'
  const ButtonIcon = startAt ? AlarmClock : ArrowDown
  const button = text.trim()
    ? 'Add link'
    : reading
      ? 'Checking'
      : chosen.length > 1
        ? `${verb} ${chosen.length} files`
        : verb

  return (
    <Dialog
      title={titleOf(staged)}
      className={staged.length > 1 ? 'add add-many' : 'add'}
      control={dialog}
      // A long list that was sorted out by hand should not vanish with one stray click.
      dismissable={staged.length < 2}
      onClose={props.onClose}
    >
      {(close) => (
        <form className="add-form" onSubmit={submit}>
          {staged.some((link) => link.info?.needsTools) && (
            <VideoSetup tools={props.tools} onInstall={props.onInstallTools} />
          )}

          {only && (
            <>
              <div className="add-one" data-problem={Boolean(only.problem) || undefined}>
                {icon(only, 52, optionsOf(only, common).quality)}
                {titleFor(only) ? <h3>{titleFor(only)}</h3> : nameField(only)}
                <p className="add-facts">
                  <span title={only.url}>
                    <SiteIcon url={only.url} size={14} />
                    {siteOf(only.url).name}
                  </span>
                  <span>{noteFor(only, downloads, optionsOf(only, common).quality)}</span>
                </p>
              </div>
              {!only.problem && !only.info?.needsTools && fields(only)}
            </>
          )}

          {staged.length > 1 && (
            <>
              <div className="add-pick">
                <Checkbox
                  label="Select all"
                  checked={chosen.length > 0 && chosen.length === possible.length}
                  mixed={chosen.length > 0 && chosen.length < possible.length}
                  onChange={() =>
                    onChange(
                      possible.map(({ url }) => url),
                      { chosen: chosen.length < possible.length },
                    )
                  }
                />
                <span>
                  {chosen.length} of {staged.length} selected
                </span>
                <span className="add-notice" title={notice}>
                  {notice}
                </span>
                <SwipeField
                  className="add-group"
                  label="Name of the group"
                  action="Keep together as a group"
                  hint={chosen.length > 1 ? 'Keep together as a group' : 'A group needs two or more files'}
                  icon={<GroupIcon size={16} />}
                  setting
                  open={grouped}
                  disabled={chosen.length < 2}
                  onOpen={setTogether}
                  value={group}
                  onChange={(event) => setGroupName(event.target.value)}
                />
              </div>
              {/* The height does not follow what is open in it, so that the dialog stays where it is. */}
              <ul
                className="add-list"
                style={{ height: Math.min(MOST, Math.max(LEAST, staged.length * LINE - 2)) }}
              >
                {staged.map((link) => {
                  const usable = isUsable(link)
                  const isOpen = opened === link.url
                  const own = Object.entries(link.own).some(
                    ([key, value]) => value !== common[key as keyof Options],
                  )
                  return (
                    <li
                      key={link.url}
                      data-open={isOpen || undefined}
                      data-off={(usable && !link.chosen) || undefined}
                      data-problem={Boolean(link.problem) || undefined}
                    >
                      <div className="add-row">
                        {usable ? (
                          <Checkbox
                            label={`Download ${link.name}`}
                            checked={link.chosen}
                            onChange={(range) => choose(link, range)}
                          />
                        ) : (
                          <span />
                        )}
                        {/* Options of its own only show in its fields. */}
                        {icon(link, 30, common.quality)}
                        {isOpen ? (
                          nameField(link)
                        ) : (
                          <button
                            type="button"
                            className="add-title"
                            title={link.name}
                            onClick={(event) => usable && choose(link, event.shiftKey)}
                          >
                            {titleFor(link) ?? link.name}
                          </button>
                        )}
                        <span className="add-note">{noteFor(link, downloads, common.quality)}</span>
                        {own && usable && (
                          <button
                            type="button"
                            className="icon-button add-reset"
                            aria-label={`Same options as the others for ${link.name}`}
                            title="Same options as the others"
                            onClick={() => onChange([link.url], { own: {} })}
                          >
                            <RotateCcw size={14} />
                          </button>
                        )}
                        {usable ? (
                          <button
                            type="button"
                            className="icon-button"
                            aria-label={`Options for ${link.name}`}
                            title="Options for this one"
                            aria-expanded={isOpen}
                            onClick={(event) => open(link, event.currentTarget.closest('li'))}
                          >
                            <SlidersHorizontal size={15} />
                          </button>
                        ) : (
                          <button
                            type="button"
                            className="icon-button"
                            aria-label={`Remove ${link.name}`}
                            title="Remove"
                            onClick={() => props.onUnstage(link.url)}
                          >
                            <X size={15} />
                          </button>
                        )}
                      </div>
                      <Shut open={isOpen}>
                        {() => (
                          <div className="add-own">
                            {link.asking && (
                              <p className="note add-asking">
                                <LoaderCircle size={14} className="spin" aria-hidden /> Checking its qualities
                              </p>
                            )}
                            {fields(link)}
                          </div>
                        )}
                      </Shut>
                    </li>
                  )
                })}
              </ul>
              <div className="add-common">
                <h3>Options for all</h3>
                <OptionFields
                  options={common}
                  globalLimit={settings.speedLimit}
                  qualities={videos.length ? qualitiesOf(videos.map(({ info }) => info!)) : undefined}
                  onChange={(changes) => setCommon((all) => ({ ...all, ...changes }))}
                  onPickFolder={props.onPickFolder}
                />
              </div>
            </>
          )}

          {staged.length === 0 && (
            <>
              <label className="link-box">
                <Link2 size={17} aria-hidden />
                <input
                  type="text"
                  aria-label="Links to download"
                  data-focus
                  spellCheck={false}
                  autoComplete="off"
                  placeholder="Paste one or more links"
                  {...linkField}
                />
              </label>
              {badText && text.trim() ? (
                <p className="field-error">{NOT_A_LINK}</p>
              ) : (
                <p className="note">
                  A file, a video page, or a whole playlist. Several links at once work too.
                </p>
              )}
            </>
          )}

          <div className="dialog-actions">
            {staged.length > 0 && (
              <div className="add-start">
                <SwipeField
                  className="add-more"
                  label="Another link"
                  action="Add another link"
                  icon={<ListPlus size={17} />}
                  open={adding}
                  onOpen={setLinking}
                  placeholder="Paste another link"
                  {...linkField}
                />
                <button
                  type="button"
                  className="icon-button add-queue"
                  aria-label="Download one after another"
                  title="Queue: one after another, when nothing else runs"
                  aria-pressed={queued}
                  onClick={() => setQueued(!queued)}
                >
                  {queued ? <ListChecks key="on" size={17} className="pop" /> : <ListOrdered size={17} />}
                </button>
                {/* The time makes room for the field of another link. */}
                <div
                  className="swipe-field add-snooze"
                  data-open={(startAt !== undefined && !adding) || undefined}
                  data-set={startAt !== undefined || undefined}
                >
                  <Popover
                    className="icon-button"
                    panelClassName="snooze"
                    label="Snooze"
                    title={startAt ? `Starts ${formatSoon(startAt)}` : 'Snooze: start at a time'}
                    trigger={<AlarmClock size={17} />}
                  >
                    {(close) => (
                      <SnoozePicker
                        value={startAt}
                        onPick={(at) => {
                          setStartAt(at)
                          close()
                        }}
                      />
                    )}
                  </Popover>
                  {startAt !== undefined && (
                    <>
                      <span className="add-snooze-time">{formatSoon(startAt)}</span>
                      <button
                        type="button"
                        className="icon-button"
                        aria-label="Do not snooze"
                        title="Do not snooze"
                        onClick={() => setStartAt(undefined)}
                      >
                        <X size={14} />
                      </button>
                    </>
                  )}
                </div>
                {total > 0 && (
                  <span className="add-total">
                    <span>
                      {videos.length ? 'About ' : ''}
                      {formatBytes(total)}
                    </span>
                  </span>
                )}
              </div>
            )}
            <button type="button" className="button" onClick={close}>
              Cancel
            </button>
            <button
              ref={send}
              className="button button-primary button-send"
              data-sending={sending || undefined}
              disabled={!text.trim() && (chosen.length === 0 || reading)}
              data-focus={staged.length > 0 || undefined}
            >
              {button}
              {reading && !text.trim() ? (
                <LoaderCircle size={15} className="spin" aria-hidden />
              ) : (
                <ButtonIcon size={15} aria-hidden />
              )}
            </button>
          </div>
        </form>
      )}
    </Dialog>
  )
}

function noteFor(link: StagedLink, downloads: Download[], quality: QualityId): string {
  if (link.problem) return link.problem
  if (!link.name.trim()) return 'Give the file a name'
  if (downloads.some((download) => download.url === link.url)) return 'Already in your list'
  if (!link.info) return 'Checking'
  if (link.info.needsTools) return 'Waiting for the setup'
  const size = sizeOf(link, quality)
  if (!link.info.video) return size ? formatBytes(size) : 'Size unknown'
  const { seconds } = link.info
  return [seconds && formatClock(seconds), size && `about ${formatBytes(size)}`].filter(Boolean).join(', ')
}
