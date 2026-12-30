import { Dialogs } from '@wailsio/runtime'

/** Resolves to undefined when the person cancels. */
export async function pickFolder(current: string): Promise<string | undefined> {
  const picked = await Dialogs.OpenFile({
    Title: 'Choose where to save',
    Directory: current,
    CanChooseDirectories: true,
    CanChooseFiles: false,
    CanCreateDirectories: true,
  })
  return picked || undefined
}

/** Resolves to undefined when the person cancels. */
export async function pickCookies(): Promise<string | undefined> {
  const picked = await Dialogs.OpenFile({
    Title: 'Choose your cookies.txt file',
    CanChooseFiles: true,
    Filters: [{ DisplayName: 'Text files', Pattern: '*.txt' }],
  })
  return picked || undefined
}
