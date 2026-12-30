import {
  AlarmClock,
  ArrowDown,
  ArrowRight,
  FileDown,
  FileSearch,
  Fingerprint,
  Group as GroupIcon,
  Link2,
  ListChecks,
  ListOrdered,
  ListPlus,
  LoaderCircle,
  Magnet,
  PackageOpen,
  RotateCcw,
  SlidersHorizontal,
  X,
} from 'lucide-react'
import {
  type ChangeEvent,
  type ClipboardEvent,
  type FormEvent,
  type KeyboardEvent,
  memo,
  type ReactNode,
  useEffect,
  useRef,
  useState,
} from 'react'
import type {
  BrowserLink,
  Download,
  NewDownload,
  QualityId,
  Settings,
  SiteFiles as Found,
  ToolsStatus,
} from './backend/types'
import { Checkbox } from './Checkbox'
import { findChecksum } from './checksum'
import { FileIcon } from './FileIcon'
import { formatBytes, formatClock } from './format'
import { findLinks, hashOf, isMagnet } from './links'
import { MOVE, still } from './motion'
import { OptionFields } from './OptionFields'
import { Popover } from './Popover'
import { qualitiesOf } from './quality'
import { Shut } from './Shut'
import { SiteIcon } from './SiteIcon'
import { siteOf } from './sites'
import { SiteFiles, useSiteSearch, wantedOf } from './SiteFiles'
import { SnoozePanel } from './SnoozePicker'
import {
  fileOf,
  hasFiles,
  isTorrent,
  isUsable,
  isWaiting,
  isZip,
  listsFiles,
  type Options,
  optionsOf,
  sizeOf,
  type StagedLink,
  suggestGroup,
  takesSome,
  toDownload,
} from './staged'
import { SwipeField } from './SwipeField'
import { complain, forgive } from './Toast'
import { readTorrents } from './torrentFile'
import { TorrentFiles } from './TorrentFiles'
import { TorrentNotice } from './TorrentNotice'
import { VideoSetup } from './VideoSetup'
import { formatSoon } from './waiting'

export interface AddProps {
  staged: StagedLink[]
  notice?: string
  downloads: Download[]
  settings: Settings
  tools: ToolsStatus
  onInstallTools: () => void
  /** The person has read how torrents work. */
  onKnowTorrents: () => void
  onStage: (links: (string | BrowserLink)[]) => void
  onChange: (urls: string[], changes: Partial<StagedLink>) => void
  onUnstage: (url: string) => void
  /** The person opened the options of one link. */
  onOpen: (link: StagedLink) => void
  /** The person wants to choose from the files in a ZIP file. */
  onLookInside: (url: string) => void
  /** The person wants a .torrent file itself instead of what is in it, or the other way around. */
  onSwapTorrent: (url: string) => void
  /** The person wants to choose from the files of a page. Left out where there is no room for that. */
  onTakeFiles?: (url: string, found: Pick<Found, 'title' | 'files'>) => void
  onPickFolder: (current: string) => Promise<string | undefined>
  /** Resolves to where the new downloads are in the window, or to nothing when it failed. */
  onDownload: (downloads: NewDownload[], group?: string) => Promise<HTMLElement[] | undefined>
  onCancel: () => void
  /** They were added, and this is what onDownload gave. */
  onAdded: (rows: HTMLElement[]) => void
}

const NOTHING: Download[] = []

/** Draws its part again only when something in "of" is new. A website can have thousands of files. */
const Held = memo(
  ({ draw }: { of: unknown[]; draw: () => ReactNode }) => draw(),
  (old, next) => old.of.every((one, at) => one === next.of[at]),
)
const NOT_A_CHECKSUM = 'That is not a checksum. Cosmic knows MD5, SHA-1, SHA-256, SHA-384 and SHA-512.'
const NOT_A_LINK = 'That is not a link. Links start with http://, https:// or magnet:.'
/** A line of the list with the gap after it, and the least and most height of all of them together. */
const [LINE, LEAST, MOST] = [48, 190, 460]
/** Long enough to see the arrow of the button drop. */
const DROP = 140
const wait = (time: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, time))

/** Everything about new downloads: paste links, pick from a list, choose the options. */
export function AddForm(props: AddProps) {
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
  /** What the finished file should have. The field stays open while there is something in it. */
  const [checksum, setChecksum] = useState('')
  const [comparing, setComparing] = useState(false)
  const [sending, setSending] = useState(false)
  // What was just added does not count as there already while the dialog closes.
  const downloads = sending ? NOTHING : props.downloads
  const last = useRef<string>(undefined)
  const have = new Set(downloads.flatMap(({ url, torrent }) => (torrent ? [url, torrent.hash] : url)))

  const only = staged.length === 1 ? staged[0] : undefined
  const site = useSiteSearch()
  /** The files of the page, instead of the page itself. */
  const search = only && site.search?.url === only.url ? site.search : undefined
  const wanted = search ? wantedOf(search) : []
  const possible = staged.filter(isUsable)
  const isChosen = (link: StagedLink) => isUsable(link) && (link.chosen || link === only) && hasFiles(link)
  const chosen = possible.filter(isChosen)
  const order = useRef<string[]>([])
  order.current = possible.map(({ url }) => url)
  const videos = possible.filter((link) => link.info?.video)
  const reading = chosen.some(isWaiting)
  const group = groupName ?? (chosen.length ? suggestGroup(chosen) : '')
  const sizes = chosen.map((link) => sizeOf(link, optionsOf(link, common).quality))

  // Enter starts the download as soon as there is something to start.
  const send = useRef<HTMLButtonElement>(null)
  const ready = search ? wanted.length > 0 : chosen.length > 0 && !reading
  useEffect(() => {
    if (ready && document.activeElement?.matches('dialog, body')) send.current?.focus()
  }, [ready, adding])

  const linkBox = useRef<HTMLInputElement>(null)
  const filePicker = useRef<HTMLInputElement>(null)
  const grouped = together && chosen.length > 1
  const total = sizes.every((size) => size !== undefined)
    ? sizes.reduce<number>((sum, size) => sum + size!, 0)
    : 0
  /** Only one file can have it, and nobody knows it for a video. */
  const compares = Boolean(
    only &&
    !search &&
    isUsable(only) &&
    only.info &&
    !only.info.video &&
    !isTorrent(only) &&
    !takesSome(only),
  )
  const badChecksum = compares && checksum.trim() !== '' && !findChecksum(checksum)
  /** One file has nothing to wait for. */
  const inTurn = queued && chosen.length > 1
  /** The first torrent begins with something to read. */
  const explains = staged.some(isTorrent) && !settings.knowsTorrents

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
    if (search) {
      if (wanted.length) props.onTakeFiles?.(search.url, { title: search.found!.title, files: wanted })
      return
    }
    if (chosen.length === 0 || reading || sending) return
    if (badChecksum) return complain(NOT_A_CHECKSUM)
    setSending(true)
    const [added] = await Promise.all([
      props.onDownload(
        chosen.map((link) => ({
          ...toDownload(link, common),
          startAt,
          oneByOne: inTurn,
          ...(compares && { checksum }),
        })),
        grouped ? group : undefined,
      ),
      wait(still.matches ? 0 : DROP),
    ])
    if (!added) return setSending(false)
    props.onAdded(added)
    if (explains) props.onKnowTorrents()
  }

  /** For .torrent files from the disk. */
  const openFiles = async (files: File[]): Promise<void> => {
    try {
      props.onStage(await readTorrents(files))
    } catch (reason) {
      complain((reason as Error).message)
    }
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
    const urls = order.current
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
      torrent={isTorrent(link)}
      onChange={(changes) => onChange([link.url], { own: { ...link.own, ...changes } })}
      onPickFolder={props.onPickFolder}
    />
  )

  const filesOf = (link: StagedLink) => {
    // They can still be seen while they fold away.
    const { url, info, skip = [] } = link.contents ?? link
    return (
      <Shut className="add-files" open={listsFiles(link)}>
        {() =>
          info?.files && (
            <TorrentFiles
              files={info.files}
              skip={skip}
              note={
                isZip(link)
                  ? takesSome(link)
                    ? 'They come unpacked'
                    : 'The ZIP file stays as it is'
                  : undefined
              }
              onChange={(skip) => onChange([url], { skip })}
            />
          )
        }
      </Shut>
    )
  }

  const lookInside = (link: StagedLink) =>
    isZip(link) &&
    !link.info!.files && (
      <button
        type="button"
        className="add-look"
        disabled={link.looking}
        onClick={() => props.onLookInside(link.url)}
      >
        {link.looking ? (
          <LoaderCircle size={14} className="spin" aria-hidden />
        ) : (
          <PackageOpen size={14} aria-hidden />
        )}
        {link.looking ? 'Looking inside' : 'Choose files inside'}
      </button>
    )

  const swapTorrent = (link: StagedLink) => {
    const other = link.info?.source ?? link.contents
    if (!other) return null
    const Icon = link.contents ? Magnet : FileDown
    return (
      <button
        type="button"
        className="add-look"
        onClick={() => {
          props.onSwapTorrent(link.url)
          if (opened === link.url) setOpened(other.url)
        }}
      >
        <Icon size={14} aria-hidden />
        {link.contents ? 'Download what is in it' : 'Only the .torrent file'}
      </button>
    )
  }

  const findFiles = (link: StagedLink) =>
    props.onTakeFiles &&
    link.info?.page && (
      <button
        type="button"
        className="add-look"
        aria-expanded={Boolean(search)}
        onClick={() => (search ? site.leave() : site.start(link.url, 'page'))}
      >
        {search ? <X size={14} aria-hidden /> : <FileSearch size={14} aria-hidden />}
        {search ? 'Only the page itself' : 'Find files on this page'}
      </button>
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
      data-flies={isChosen(link) || undefined}
      data-waiting={(!link.info && !link.problem) || undefined}
    >
      <FileIcon {...fileOf(link, quality)} size={size} />
    </span>
  )

  const verb = startAt ? 'Snooze' : inTurn ? 'Queue' : 'Download'
  const ButtonIcon = search ? ArrowRight : startAt ? AlarmClock : ArrowDown
  const button = text.trim()
    ? 'Add link'
    : search
      ? search.progress
        ? 'Looking'
        : wanted.length
          ? `Choose from ${wanted.length.toLocaleString('en')} ${wanted.length === 1 ? 'file' : 'files'}`
          : 'No files'
      : reading
        ? 'Checking'
        : chosen.length > 1
          ? `${verb} ${chosen.length} files`
          : verb

  return (
    <form className="add-form" onSubmit={submit}>
      {staged.some((link) => link.info?.needsTools) && (
        <VideoSetup tools={props.tools} onInstall={props.onInstallTools} />
      )}

      <Shut open={explains}>{() => <TorrentNotice onKnow={props.onKnowTorrents} />}</Shut>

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
              <span>{noteFor(only, have)}</span>
              {lookInside(only)}
              {swapTorrent(only)}
              {findFiles(only)}
            </p>
            {total > 0 && !search && (
              <span className="add-size">
                {only.info?.video && <small>About</small>} {formatBytes(total)}
              </span>
            )}
          </div>
          {search && (
            <SiteFiles
              search={search}
              onDepth={(depth) => site.start(only.url, depth)}
              onWithout={site.without}
            />
          )}
          {filesOf(only)}
          {!search && !only.problem && !only.info?.needsTools && fields(only)}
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
              {total > 0 && `, ${videos.length ? 'about ' : ''}${formatBytes(total)}`}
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
              const note = noteFor(link, have)
              const own = Object.entries(link.own).some(
                ([key, value]) => value !== common[key as keyof Options],
              )
              const draw = () => (
                <li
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
                    <span className="add-note">
                      {[note, sizeNote(link, common.quality)].filter(Boolean).join(', ')}
                    </span>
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
                        {link.asking && link.info?.video && (
                          <p className="note add-asking">
                            <LoaderCircle size={14} className="spin" aria-hidden /> Checking its qualities
                          </p>
                        )}
                        {lookInside(link)}
                        {swapTorrent(link)}
                        {filesOf(link)}
                        {fields(link)}
                      </div>
                    )}
                  </Shut>
                </li>
              )
              return (
                <Held
                  key={link.contents?.url ?? link.url}
                  of={[link, isOpen, note, common, settings]}
                  draw={draw}
                />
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
              A file, a video page, a whole playlist, or a torrent. Several links at once work too.
            </p>
          )}
          <input
            ref={filePicker}
            type="file"
            accept=".torrent"
            multiple
            hidden
            onChange={(event) => {
              void openFiles([...(event.target.files ?? [])])
              event.target.value = ''
            }}
          />
        </>
      )}

      <div className="dialog-actions">
        {staged.length === 0 && (
          <button
            type="button"
            className="button button-quiet add-file"
            onClick={() => filePicker.current?.click()}
          >
            <Magnet size={15} aria-hidden /> Open a .torrent file
          </button>
        )}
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
            <span
              title={
                chosen.length > 1
                  ? 'Queue: one after another, when nothing else runs'
                  : 'A queue needs two or more files'
              }
            >
              <button
                type="button"
                className="icon-button add-queue"
                aria-label="Download one after another"
                aria-pressed={inTurn}
                disabled={chosen.length < 2}
                onClick={() => setQueued(!queued)}
              >
                {inTurn ? <ListChecks key="on" size={17} className="pop" /> : <ListOrdered size={17} />}
              </button>
            </span>
            {/* The time makes room for the field of another link. */}
            <div
              className="swipe-field add-snooze"
              data-open={(startAt !== undefined && !adding && !comparing) || undefined}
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
                  <SnoozePanel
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
            {compares && (
              <SwipeField
                className="add-checksum"
                label="Checksum from the website"
                action={checksum ? 'Checksum: compared when the file is there' : 'Compare with a checksum'}
                icon={<Fingerprint size={17} />}
                open={comparing && !adding}
                onOpen={(open) => {
                  setAdding(false)
                  setComparing(open)
                }}
                placeholder="Paste its checksum"
                value={checksum}
                aria-invalid={badChecksum || undefined}
                data-set={checksum !== '' || undefined}
                onChange={(event) => {
                  if (badChecksum) forgive()
                  setChecksum(event.target.value)
                }}
                onKeyDown={(event) => {
                  if (event.key !== 'Escape') return
                  event.preventDefault()
                  setComparing(false)
                }}
              />
            )}
          </div>
        )}
        <button type="button" className="button" onClick={props.onCancel}>
          Cancel
        </button>
        <button
          ref={send}
          className="button button-primary button-send"
          data-sending={sending || undefined}
          disabled={!text.trim() && !ready}
          data-focus={staged.length > 0 || undefined}
        >
          {button}
          {(search ? search.progress : reading) && !text.trim() ? (
            <LoaderCircle size={15} className="spin" aria-hidden />
          ) : (
            <ButtonIcon size={15} aria-hidden />
          )}
        </button>
      </div>
    </form>
  )
}

/** What there is to say about a link, other than its size. */
function noteFor(link: StagedLink, have: Set<string>): string {
  if (link.problem) return link.problem
  if (!link.name.trim()) return 'Give the file a name'
  const hash = isMagnet(link.url) ? hashOf(link.url) : undefined
  if (have.has(link.url) || (hash && have.has(hash))) return 'Already in your list'
  if (!link.info) return hash ? 'Looking for its files' : 'Checking'
  if (!hasFiles(link)) return 'Choose a file'
  if (link.info.torrent && !link.info.files) return 'Nobody has told its files yet'
  if (link.info.needsTools) return 'Waiting for the setup'
  if (link.info.video) return link.info.seconds ? formatClock(link.info.seconds) : ''
  if (link.asking) return 'Checking'
  if (link.info.page) return 'A web page'
  return link.info.size ? '' : 'Size unknown'
}

function sizeNote(link: StagedLink, quality: QualityId): string {
  const size = sizeOf(link, quality)
  return size ? `${link.info?.video ? 'about ' : ''}${formatBytes(size)}` : ''
}
