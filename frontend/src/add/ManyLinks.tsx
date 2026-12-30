import { Group as GroupIcon } from 'lucide-react'
import { memo, type ReactNode } from 'react'
import { formatBytes } from '../lib/format'
import { qualitiesOf } from '../lib/quality'
import { Checkbox } from '../ui/Checkbox'
import { SwipeField } from '../ui/SwipeField'
import { LinkLine } from './LinkLine'
import { noteFor } from './notes'
import { OptionFields } from './OptionFields'
import type { AddFormState } from './useAddForm'
import { t } from '../lib/lang'

/** A line of the list with the gap after it, and the least and most height of all of them together. */
const [LINE, LEAST, MOST] = [48, 190, 460]

/** Draws its part again only when something in "of" is new. A website can have thousands of files. */
const Held = memo(
  ({ draw }: { of: unknown[]; draw: () => ReactNode }) => draw(),
  (old, next) => old.of.every((one, at) => one === next.of[at]),
)

/** Several links: which of them, together or not, and the options for all. */
export function ManyLinks({ form }: { form: AddFormState }) {
  const { staged, possible, chosen, videos, total, opened, common, have, group, grouped } = form
  const globalLimit = form.settings.speedLimit
  return (
    <>
      <div className="add-pick">
        <Checkbox
          label={t('Select all')}
          checked={chosen.length > 0 && chosen.length === possible.length}
          mixed={chosen.length > 0 && chosen.length < possible.length}
          onChange={() =>
            form.props.onChange(
              possible.map(({ url }) => url),
              { chosen: chosen.length < possible.length },
            )
          }
        />
        <span>
          {t('{0} of {1} selected', chosen.length, staged.length)}
          {total > 0 &&
            (videos.length ? t(', about {0}', formatBytes(total)) : t(', {0}', formatBytes(total)))}
        </span>
        <span className="add-notice" title={form.props.notice}>
          {form.props.notice}
        </span>
        <SwipeField
          className="add-group"
          label={t('Name of the group')}
          action={t('Keep together as a group')}
          hint={chosen.length > 1 ? t('Keep together as a group') : t('A group needs two or more files')}
          icon={<GroupIcon size={16} />}
          setting
          open={grouped}
          disabled={chosen.length < 2}
          onOpen={form.setTogether}
          value={group}
          onChange={(event) => form.setGroupName(event.target.value)}
        />
      </div>
      {/* The height does not follow what is open in it, so that the dialog stays where it is. */}
      <ul className="add-list" style={{ height: Math.min(MOST, Math.max(LEAST, staged.length * LINE - 2)) }}>
        {staged.map((link) => {
          const isOpen = opened === link.url
          const note = noteFor(link, have)
          return (
            <Held
              key={link.contents?.url ?? link.url}
              of={[link, isOpen, note, common, globalLimit]}
              draw={() => (
                <LinkLine
                  link={link}
                  common={common}
                  globalLimit={globalLimit}
                  act={form.act}
                  isOpen={isOpen}
                  note={note}
                />
              )}
            />
          )
        })}
      </ul>
      <div className="add-common">
        <h3>{t('Options for all')}</h3>
        <OptionFields
          options={common}
          globalLimit={globalLimit}
          qualities={videos.length ? qualitiesOf(videos.map(({ info }) => info!)) : undefined}
          onChange={(changes) => form.setCommon((all) => ({ ...all, ...changes }))}
          onPickFolder={form.props.onPickFolder}
        />
      </div>
    </>
  )
}
