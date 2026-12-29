export function Logo({ size }: { size: number }) {
  return (
    <svg className="logo" width={size} height={size} viewBox="0 0 24 24" aria-hidden>
      <path className="logo-slow" d="M11.48 1.52L2.35 7.08A2.6 2.6 0 1 0 5.92 10.65Z" />
      <path className="logo-fast" d="M21.64 2.36L5.96 12.25A4.2 4.2 0 1 0 11.75 18.04Z" />
      <path className="logo-even" d="M23.78 11.62L14.65 17.18A2.6 2.6 0 1 0 18.22 20.75Z" />
    </svg>
  )
}
