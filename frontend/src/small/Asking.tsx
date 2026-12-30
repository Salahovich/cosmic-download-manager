import { useEffect, useRef, useState } from 'react'
import { AddForm } from '../add/AddForm'
import { isTorrent, listsFiles, type StagedLink } from '../add/staged'
import { useStaged } from '../add/useStaged'
import { backend } from '../backend'
import type { BrowserLink, Download, SmallState, ToolsStatus } from '../backend/types'
import { run } from '../ui/run'
import { LOW, NOTED, TALL, close } from './window'

/** The state before the download, with the form of the popup in Cosmic. */
export function Asking(props: {
  id: string
  state: SmallState
  onAdded: () => Promise<void>
  /** Called when the form says what the file is, or when that takes too long to wait for. */
  onReady: () => Promise<void>
  /** Called with the height it needs. */
  onSize: (height: number) => Promise<void>
}) {
  const { id, state, onAdded, onReady, onSize } = props
  const { staged, stage, change, unstage, askQualities, lookInside, swap } = useStaged(
    () => false,
    state.link,
  )
  const known = staged.some(({ info, problem }) => info || problem)
  const [knowsTorrents, setKnowsTorrents] = useState(state.settings.knowsTorrents)
  const height = staged.some(listsFiles) ? TALL : staged.some(isTorrent) && !knowsTorrents ? NOTED : LOW
  const sized = useRef<Promise<void>>(undefined)
  useEffect(() => {
    sized.current = onSize(height)
  }, [height, onSize])
  useEffect(() => {
    // It has its size before anybody sees it.
    const timer = setTimeout(() => void sized.current?.then(onReady), known ? 0 : PATIENCE)
    return () => clearTimeout(timer)
  }, [known, onReady])

  // Several files need room to choose from, and the video tools are set up in Cosmic.
  const large = staged.length > 1 || staged.some(({ info }) => info?.needsTools)
  const links = useRef(staged)
  links.current = staged
  useEffect(() => {
    if (large) void run(() => backend.openInCosmic(id, links.current.map(toLink)))
  }, [large, id])

  return (
    <div className="small-body">
      {staged.length > 0 && (
        <AddForm
          staged={staged.slice(0, 1)}
          downloads={NOTHING}
          settings={{ ...state.settings, knowsTorrents }}
          tools={NO_TOOLS}
          onInstallTools={() => {}}
          onKnowTorrents={() => {
            setKnowsTorrents(true)
            void run(() => backend.updateSettings({ knowsTorrents: true }))
          }}
          onStage={stage}
          onChange={change}
          onUnstage={unstage}
          onOpen={askQualities}
          onLookInside={lookInside}
          onSwapTorrent={swap}
          onPickFolder={(current) => backend.pickFolder(current)}
          onDownload={async ([entry]) =>
            (await run(() => backend.addFromSmall(id, entry!))) ? [] : undefined
          }
          onAdded={() => void onAdded()}
          onCancel={close}
        />
      )}
    </div>
  )
}

/** A server that has not answered by then is asked in front of the person. In milliseconds. */
const PATIENCE = 500

const NOTHING: Download[] = []
const NO_TOOLS: ToolsStatus = { ready: true, installing: false, received: 0, size: 0 }

/** A name that only comes from the link is no use to anybody. */
const toLink = ({ url, name, renamed, asked }: StagedLink): BrowserLink => ({
  url,
  name: renamed ? name : '',
  asked,
})
