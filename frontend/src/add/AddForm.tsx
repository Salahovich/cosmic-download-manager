import { Shut } from '../ui/Shut'
import { AddActions } from './AddActions'
import { ManyLinks } from './ManyLinks'
import { NoLinks } from './NoLinks'
import { OneLink } from './OneLink'
import { TorrentNotice } from './TorrentNotice'
import { type AddProps, useAddForm } from './useAddForm'
import { VideoSetup } from './VideoSetup'

/** Everything about new downloads: paste links, pick from a list, choose the options. */
export function AddForm(props: AddProps) {
  const form = useAddForm(props)
  const { staged, only, explains } = form
  return (
    <form className="add-form" onSubmit={form.submit}>
      {staged.some((link) => link.info?.needsTools) && (
        <VideoSetup tools={props.tools} onInstall={props.onInstallTools} />
      )}
      <Shut open={explains}>{() => <TorrentNotice onKnow={props.onKnowTorrents} />}</Shut>
      {only && <OneLink form={form} link={only} />}
      {staged.length > 1 && <ManyLinks form={form} />}
      {staged.length === 0 && <NoLinks form={form} />}
      <AddActions form={form} />
    </form>
  )
}
