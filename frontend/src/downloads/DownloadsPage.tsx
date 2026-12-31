import { Activity } from 'lucide-react'
import { type ReactNode, useCallback, useEffect, useRef, useState } from 'react'
import { backend } from '../backend'
import type { AppState, Download } from '../backend/types'
import type { Line } from '../lib/lines'
import { type View, VIEW_NAMES } from '../lib/views'
import { isInLine } from '../lib/waiting'
import { EmptyView, NoMatches } from '../ui/Empty'
import { Pager } from '../ui/Pager'
import { run } from '../ui/run'
import { Titlebar } from '../ui/Titlebar'
import { type Arrangement, NO_FILTERS } from './arrange'
import { Card } from './Card'
import { DetailsDialog } from './dialogs/DetailsDialog'
import { GroupHead } from './GroupHead'
import { PartsViewControl, usePartsView } from './partsView'
import { Row } from './Row'
import { SearchField } from './SearchField'
import { SectionHeading } from './SectionHeading'
import { SpeedModeSwitch } from './SpeedModeSwitch'
import { TaskDialog } from './TaskDialog'
import { Toolbar } from './Toolbar'
import { useDialogs } from './useDialogs'
import { useFollow } from './useFollow'
import { useLines } from './useLines'
import { useListKeys } from './useListKeys'
import { useListMotion } from './useListMotion'
import { useRoomMotion } from './useRoomMotion'
import { useSelection } from './useSelection'
import { WhenDoneButton } from './WhenDone'
import { t } from '../lib/lang'

interface Props {
  state: AppState
  view: View
  arrangement: Arrangement
  onArrange: (changes: Partial<Arrangement>) => void
  /** The downloads that were just added. */
  fresh: string[]
  /** The download to scroll to and light up. */
  revealed?: { id: string }
  /** What is above the list. It fills the page while there are no downloads at all. */
  children: ReactNode
}

const idsOf = (entries: Download[]): string[] => entries.map(({ id }) => id)

export function DownloadsPage(props: Props) {
  const { state, view, arrangement, onArrange, fresh, revealed, children } = props
  const { downloads, settings } = state
  const { layout } = settings
  const partsView = usePartsView(settings.partsView)
  const list = useRef<HTMLUListElement>(null)
  const [opened, setOpened] = useState<{ id: string; layout: string }>()
  const lines = useLines(state, view, arrangement)
  const { all, unfinished, failed, finished, shown, ids, page, pages } = lines
  const { selected, toggle: select, selectMany, selectAll, clear } = useSelection(ids)
  const { task, ask } = useDialogs(downloads)

  const openId = opened?.layout === layout ? opened.id : undefined
  const details = layout === 'cards' && openId ? downloads.find(({ id }) => id === openId) : undefined
  const toggle = useCallback(
    (id: string) =>
      setOpened((current) => (current?.id === id && current.layout === layout ? undefined : { id, layout })),
    [layout],
  )

  useEffect(clear, [view, clear])
  useListMotion(list, `${lines.lines.map(({ id }) => id).join()} ${openId}`, {
    layout,
    page,
    view,
    arrangement,
  })
  useRoomMotion(list, settings.showSpeed)
  useFollow(lines.turnTo, fresh, revealed)
  useListKeys({
    selected,
    busy: Boolean(task || details),
    onSelectAll: selectAll,
    onRemove: (ids) => ask.remove(ids, false),
    onClear: clear,
  })

  const Item = layout === 'cards' ? Card : Row
  const draw = (line: Line): ReactNode => {
    if (line.kind === 'section')
      return (
        <SectionHeading
          key={line.id}
          section={line}
          lines={lines}
          onClear={() => ask.remove(idsOf(finished), false)}
        />
      )
    if (line.kind === 'group')
      return (
        <GroupHead
          key={line.id}
          group={line.group}
          members={line.members}
          all={downloads.filter(({ group }) => group === line.group.id)}
          open={lines.isOpen(line.group)}
          selected={selected}
          onSelect={selectMany}
          onSnooze={ask.snooze}
          onRename={ask.rename}
          onRemove={(ids) => ask.remove(ids, true)}
        />
      )
    const { id, download, grouped } = line
    return (
      <Item
        key={id}
        download={download}
        grouped={grouped}
        open={openId === id}
        selected={selected.has(id)}
        arrival={fresh.includes(id) ? fresh.indexOf(id) : undefined}
        onToggle={toggle}
        onSelect={select}
        onEdit={ask.edit}
        onSnooze={ask.snooze}
        onCheck={ask.checksum}
        onRemove={ask.removeOne}
      />
    )
  }

  const goTo = (next: number): void => {
    lines.goTo(next)
    list.current?.closest('.list')?.scrollTo(0, 0)
  }

  return (
    <PartsViewControl value={partsView}>
      <Titlebar title={VIEW_NAMES[view]}>
        {downloads.length > 0 && (
          <WhenDoneButton
            action={state.whenDone.action}
            busy={downloads.some(({ status }) => status === 'active' || status === 'queued')}
          />
        )}
        {downloads.length > 0 && (
          <button
            className="icon-button"
            aria-label={t('Total speed')}
            aria-pressed={settings.showSpeed}
            title={settings.showSpeed ? t('Hide the total speed') : t('Show the total speed')}
            onClick={() => run(() => backend.updateSettings({ showSpeed: !settings.showSpeed }))}
          >
            <Activity size={16} />
          </button>
        )}
        <SpeedModeSwitch
          mode={settings.speedMode}
          slowSpeed={settings.slowSpeed}
          moderateSpeed={settings.moderateSpeed}
          onChange={(speedMode) => run(() => backend.updateSettings({ speedMode }))}
        />
        <SearchField value={arrangement.search} onChange={(search) => onArrange({ search })} />
      </Titlebar>
      <div className="top" data-alone={downloads.length === 0 || undefined}>
        {children}
      </div>
      {downloads.length > 0 && (
        <Toolbar
          all={all}
          shown={shown.length}
          selectable={ids.length}
          running={idsOf(unfinished.filter(isInLine))}
          paused={idsOf(unfinished.filter(({ status }) => status === 'paused'))}
          failed={idsOf(failed)}
          onRemoveAll={() => ask.remove(idsOf(shown), false)}
          selected={selected.size ? shown.filter(({ id }) => selected.has(id)) : []}
          filters={arrangement.filters}
          sort={arrangement.sort}
          layout={layout}
          onFilters={(filters) => onArrange({ filters })}
          onSort={(sort) => onArrange({ sort })}
          onLayout={(layout) => run(() => backend.updateSettings({ layout }))}
          onSelectAll={selectAll}
          onClear={clear}
          onEdit={ask.edit}
          onSnooze={ask.snooze}
          onGroup={ask.group}
          onRemove={(downloads) => ask.remove(idsOf(downloads), false)}
        />
      )}
      {downloads.length > 0 && (
        <div className="list" data-selecting={selected.size > 0 || undefined}>
          {shown.length > 0 ? (
            <>
              <ul ref={list} className={layout === 'cards' ? 'lines cards' : 'lines'}>
                {lines.lines.map(draw)}
              </ul>
              {pages > 1 && <Pager page={page} pages={pages} onPage={goTo} />}
            </>
          ) : all.length > 0 ? (
            <NoMatches onReset={() => onArrange({ search: '', filters: NO_FILTERS })} />
          ) : (
            <EmptyView key={view} view={view} />
          )}
        </div>
      )}
      {details && <DetailsDialog download={details} onClose={() => setOpened(undefined)} />}
      <TaskDialog
        task={task}
        downloads={downloads}
        globalLimit={settings.speedLimit}
        onDone={clear}
        onClose={() => task && ask.close(task)}
      />
    </PartsViewControl>
  )
}
