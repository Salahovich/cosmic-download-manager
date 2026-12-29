/** Only the length tells which kind a checksum is. The engine knows the same ones. */
const KINDS = new Map([
  [32, 'MD5'],
  [40, 'SHA-1'],
  [64, 'SHA-256'],
  [96, 'SHA-384'],
  [128, 'SHA-512'],
])
const CHECKSUM = /\b([0-9a-f]{128}|[0-9a-f]{96}|[0-9a-f]{64}|[0-9a-f]{40}|[0-9a-f]{32})\b/i

/** Finds a checksum in what websites write, such as "sha256:ab12…" or "ab12…  file.iso". */
export function findChecksum(text: string): { kind: string; value: string } | undefined {
  const value = CHECKSUM.exec(text)?.[0].toLowerCase()
  return value === undefined ? undefined : { kind: KINDS.get(value.length)!, value }
}
