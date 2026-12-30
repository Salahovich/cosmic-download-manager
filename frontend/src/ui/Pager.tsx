import { ChevronLeft, ChevronRight } from 'lucide-react'
import { Select } from './Select'
import { t } from '../lib/lang'
import { rich } from './rich'

interface Props {
  page: number
  pages: number
  onPage: (page: number) => void
}

export function Pager({ page, pages, onPage }: Props) {
  return (
    <nav className="pager" aria-label={t('Pages')}>
      <button
        className="icon-button"
        aria-label={t('Previous page')}
        disabled={page === 0}
        onClick={() => onPage(page - 1)}
      >
        <ChevronLeft size={17} />
      </button>
      <span className="pager-page">
        {rich(
          'Page {0} of {1}',
          <Select
            label={t('Page')}
            value={page}
            choices={Array.from({ length: pages }, (_, index) => ({ value: index, name: String(index + 1) }))}
            onChange={onPage}
          />,
          pages,
        )}
      </span>
      <button
        className="icon-button"
        aria-label={t('Next page')}
        disabled={page === pages - 1}
        onClick={() => onPage(page + 1)}
      >
        <ChevronRight size={17} />
      </button>
    </nav>
  )
}
