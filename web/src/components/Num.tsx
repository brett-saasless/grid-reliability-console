import { fmtDuration } from "./format";

// Num renders a number with its unit and, when given, a source tooltip.
export function Num({
  v,
  unit,
  src,
  digits,
}: {
  v: number | null | undefined;
  unit?: string;
  src?: string;
  digits?: number;
}) {
  if (v === null || v === undefined || Number.isNaN(v)) return <span className="muted">no data</span>;
  let txt = digits !== undefined ? v.toFixed(digits) : String(Math.round(v * 1000) / 1000);
  let shownUnit = unit;
  // Durations and flags read as words, not raw units: 600000 ms is 10 min.
  if (unit === "bool") {
    txt = v ? "yes" : "no";
    shownUnit = undefined;
  } else if (unit === "count") {
    shownUnit = undefined;
  } else if (unit === "ms" && Math.abs(v) >= 1000) {
    txt = fmtDuration(v);
    shownUnit = undefined;
  } else if (unit === "s" && Math.abs(v) >= 60) {
    txt = fmtDuration(v * 1000);
    shownUnit = undefined;
  }
  const body = (
    <>
      <span className="num">{txt}</span>
      {shownUnit && <span className="unit">{shownUnit}</span>}
    </>
  );
  if (!src) return <span>{body}</span>;
  return (
    // Focusable so keyboard users can reveal the source tooltip; a button would add a control that does nothing.
    // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex
    <span className="src" tabIndex={0} data-src={src} aria-label={`${txt} ${unit ?? ""}. Source: ${src}`}>
      {body}
    </span>
  );
}
