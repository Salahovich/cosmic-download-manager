import { type FormEvent, useEffect, useRef, useState } from 'react'
import type {
  BrowserLink,
  Download,
  NewDownload,
  Settings,
  SiteFiles as Found,
  ToolsStatus,
} from '../backend/types'
import { findChecksum } from '../lib/checksum'
import { MOVE, still } from '../lib/motion'
import { suggestGroup } from '../lib/sites'
import { complain, forgive } from '../ui/Toast'
import type { LinkActions } from './LinkParts'
import { useSiteSearch, wantedOf } from './SiteFiles'
import {
  hasFiles,
  isTorrent,
  isUsable,
  isWaiting,
  type Options,
  optionsOf,
  sizeOf,
  type StagedLink,
  takesSome,
  toDownload,
} from './staged'
import { readTorrents } from './torrentFile'
import { useLinkText } from './useLinkText'
import { t } from '../lib/lang'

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
  /** The person wants to choose from the files in an archive. */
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
const NOT_A_CHECKSUM = t('That is not a checksum. Cosmic knows MD5, SHA-1, SHA-256, SHA-384 and SHA-512.')
/** Long enough to see the arrow of the button drop. */
const DROP = 140
const wait = (time: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, time))

export type AddFormState = ReturnType<typeof useAddForm>

/** What the person has typed and chosen for new downloads, and what they can do with it. */
export function useAddForm(props: AddProps) {
  const { staged, settings, onChange } = props
  /** An AI agent can have chosen something already. */
  const asked = staged[0]?.asked
  const link = useLinkText(staged.length === 0, props.onStage)
  /** The folder that an agent wants for all of them. It has to be seen, so it belongs to the options for all. */
  const [folder] = useState(
    asked?.folder && staged.every((link) => link.own.folder === asked.folder) && asked.folder,
  )
  const [common, setCommon] = useState<Options>({
    folder: folder || settings.folder,
    connections: settings.connections,
    speedLimit: null,
    quality: settings.videoQuality,
  })
  const [opened, setOpened] = useState<string>()
  const [together, setTogether] = useState(true)
  /** Undefined until the person types one. */
  const [groupName, setGroupName] = useState<string>()
  /** Waits until nothing else runs. */
  const [queued, setQueued] = useState(asked?.oneByOne ?? false)
  const [startAt, setStartAt] = useState(asked?.startAt)
  /** What the finished file should have. The field stays open while there is something in it. */
  const [checksum, setChecksum] = useState(asked?.checksum ?? '')
  const [comparing, setComparing] = useState(Boolean(asked?.checksum))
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

  const first = useRef(staged)
  useEffect(() => {
    if (!folder) return
    for (const link of first.current) {
      const { folder: _, ...own } = link.own
      onChange([link.url], { own })
    }
  }, [folder, onChange])

  // Enter starts the download as soon as there is something to start.
  const send = useRef<HTMLButtonElement>(null)
  const ready = search ? wanted.length > 0 : chosen.length > 0 && !reading
  useEffect(() => {
    if (ready && document.activeElement?.matches('dialog, body')) send.current?.focus()
  }, [ready, link.adding])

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

  const submit = async (event: FormEvent): Promise<void> => {
    event.preventDefault()
    if (link.text.trim()) return void link.stageText()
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

  const act: LinkActions = {
    isChosen,
    choose,
    open,
    change: ({ url }, changes) => onChange([url], changes),
    remove: ({ url }) => props.onUnstage(url),
    lookInside: ({ url }) => props.onLookInside(url),
    swapTorrent: ({ url, info, contents }) => {
      props.onSwapTorrent(url)
      if (opened === url) setOpened((info?.source ?? contents)?.url)
    },
    pickFolder: props.onPickFolder,
  }

  return {
    props,
    staged,
    settings,
    link,
    filePicker,
    openFiles,
    only,
    videos,
    possible,
    chosen,
    opened,
    act,
    common,
    setCommon,
    have,
    total,
    group,
    grouped,
    setTogether,
    setGroupName,
    inTurn,
    toggleTurns: () => setQueued(!queued),
    startAt,
    setStartAt,
    compares,
    comparing,
    openChecksum: (open: boolean): void => {
      link.setAdding(false)
      setComparing(open)
    },
    checksum,
    badChecksum,
    writeChecksum: (value: string): void => {
      if (badChecksum) forgive()
      setChecksum(value)
    },
    site,
    search,
    wanted,
    explains,
    reading,
    ready,
    sending,
    send,
    submit,
  }
}
