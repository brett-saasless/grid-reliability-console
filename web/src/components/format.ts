// fmtDuration renders milliseconds the way people say them: 150 ms, 90 s,
// 10 min, 2 h.
export function fmtDuration(ms: number): string {
  const a = Math.abs(ms);
  const trim = (x: number) => String(Math.round(x * 10) / 10);
  if (a < 1000) return `${trim(ms)} ms`;
  if (a < 60_000) return `${trim(ms / 1000)} s`;
  if (a < 3_600_000) return `${trim(ms / 60_000)} min`;
  return `${trim(ms / 3_600_000)} h`;
}

export function fmtTime(ms?: number) {
  if (!ms) return "—";
  return new Date(ms).toISOString().replace("T", " ").slice(0, 16) + " UTC";
}

// plural picks the word ending for a count: plural(n, " is", "s are").
export const plural = (n: number, one: string, many: string) => (n === 1 ? one : many);
