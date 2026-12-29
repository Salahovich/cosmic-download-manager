import { ChevronLeft, ChevronRight } from 'lucide-react'
import { Select } from './Select'

interface Props {
  page: number
  pages: number
  onPage: (page: number) => void
}

export function Pager({ page, pages, onPage }: Props) {
  return (
    <nav className="pager" aria-label="Pages">
      <button
        className="icon-button"
        aria-label="Previous page"
        disabled={page === 0}
        onClick={() => onPage(page - 1)}
      >
        <ChevronLeft size={17} />
      </button>
      <span className="pager-page">
        Page
        <Select
          label="Page"
          value={page}
          choices={Array.from({ length: pages }, (_, index) => ({ value: index, name: String(index + 1) }))}
          onChange={onPage}
        />
        of {pages}
      </span>
      <button
        className="icon-button"
        aria-label="Next page"
        disabled={page === pages - 1}
        onClick={() => onPage(page + 1)}
      >
        <ChevronRight size={17} />
      </button>
    </nav>
  )
}
