import type { Trace } from "../types";

// request window edges taken from the trace itself, so swept runs mark their own window.
export function drMarkers(t: Trace | null): { atMs: number; label: string }[] {
  const dr = t?.channels["dr_active"];
  if (!t || !dr) return [];
  const out: { atMs: number; label: string }[] = [];
  for (let i = 1; i < dr.length; i++) {
    if (dr[i] >= 1 && dr[i - 1] < 1) out.push({ atMs: t.tMs[i], label: "Request start" });
    if (dr[i] < 1 && dr[i - 1] >= 1) out.push({ atMs: t.tMs[i], label: "Request end" });
  }
  return out;
}

// Small-multiple step chart: one row per channel, each with its own axis and
// unit; values are drawn sample-and-hold, as the evaluator reads them.
// Bands shade a time window (a fault); violations mark the instant an
// assertion failed, so the result reads off the chart without hunting.
export function TraceChart({
  trace,
  channels,
  compare,
  markers,
  bands,
  violations,
  width = 900,
  xFrom,
  xTo,
}: {
  trace: Trace;
  channels: string[];
  compare?: Trace;
  markers?: { atMs: number; label: string }[];
  width?: number;
  xFrom?: number;
  xTo?: number;
  bands?: { fromMs: number; toMs: number; label: string }[];
  violations?: { atMs: number; label: string }[];
}) {
  const rowH = 84,
    padL = 64,
    padR = 12,
    padT = 6,
    plotTop = 18,
    plotBottom = 18;
  const t0 = xFrom ?? trace.tMs[0] ?? 0;
  const t1 = xTo ?? trace.tMs[trace.tMs.length - 1] ?? 1;
  const span = Math.max(1, t1 - t0);
  const x = (t: number) => padL + ((t - t0) / span) * (width - padL - padR);
  const [xUnit, xUnitMs]: [string, number] =
    span > 600_000 ? ["min", 60_000] : span > 5_000 ? ["s", 1000] : ["ms", 1];
  const clampX = (t: number) => x(Math.min(t1, Math.max(t0, t)));
  const h = channels.length * rowH + 28;
  const path = (tr: Trace, ch: string, lo: number, hi: number, row: number) => {
    const v = tr.channels[ch];
    if (!v) return "";
    const y = (val: number) =>
      padT + row * rowH + plotTop + (rowH - plotTop - plotBottom) * (1 - (val - lo) / (hi - lo || 1));
    let d = "";
    let prevY: number | null = null;
    tr.tMs.forEach((t, i) => {
      if (t < t0 || t > t1) return;
      const px = x(t),
        py = y(v[i]);
      d += prevY === null ? `M${px},${py}` : `H${px}V${py}`;
      prevY = py;
    });
    return d;
  };
  const ticks = [0, 0.25, 0.5, 0.75, 1].map((f) => t0 + f * span);
  return (
    <figure className="m-0">
      <svg
        className="chart"
        width="100%"
        viewBox={`0 0 ${width} ${h}`}
        role="img"
        aria-label={`Trace ${trace.id}: ${channels.join(", ")}${(violations ?? []).length ? `; ${(violations ?? []).map((v) => v.label).join(", ")}` : ""}`}
      >
        {(bands ?? [])
          .filter((b) => b.toMs >= t0 && b.fromMs <= t1)
          .map((b) => (
            <g key={b.label + b.fromMs}>
              <rect
                className="fault-band"
                x={clampX(b.fromMs)}
                y={0}
                width={Math.max(2, clampX(b.toMs) - clampX(b.fromMs))}
                height={h - 24}
              />
              <text x={clampX(b.fromMs) + 3} y={10}>
                {b.label}
              </text>
            </g>
          ))}
        {channels.map((ch, row) => {
          const vals = [...(trace.channels[ch] ?? []), ...(compare?.channels[ch] ?? [])];
          let lo = Math.min(...vals),
            hi = Math.max(...vals);
          if (!Number.isFinite(lo)) {
            lo = 0;
            hi = 1;
          }
          if (hi - lo < 1e-9) {
            lo -= 1;
            hi += 1;
          }
          const top = padT + row * rowH;
          return (
            <g key={ch}>
              <line
                className="axis"
                x1={padL}
                x2={width - padR}
                y1={top + rowH - plotBottom}
                y2={top + rowH - plotBottom}
              />
              <text x={padL} y={top + 11} style={{ fill: "var(--text)" }}>
                {ch} [{trace.units[ch] ?? "?"}]
              </text>
              <text x={padL - 4} y={top + plotTop + 4} textAnchor="end">
                {+hi.toFixed(2)}
              </text>
              <text x={padL - 4} y={top + rowH - plotBottom} textAnchor="end">
                {+lo.toFixed(2)}
              </text>
              {compare && (
                <path
                  d={path(compare, ch, lo, hi, row)}
                  stroke="var(--muted)"
                  strokeDasharray="4 3"
                  fill="none"
                  strokeWidth={1.2}
                />
              )}
              <path d={path(trace, ch, lo, hi, row)} stroke="var(--trace)" fill="none" strokeWidth={1.5} />
            </g>
          );
        })}
        {(markers ?? [])
          .filter((m) => m.atMs >= t0 && m.atMs <= t1)
          .map((m) => (
            <g key={m.label + m.atMs}>
              <line
                x1={x(m.atMs)}
                x2={x(m.atMs)}
                y1={0}
                y2={h - 24}
                stroke="var(--amber)"
                strokeDasharray="2 2"
              />
              <text x={x(m.atMs) + 3} y={h - 26}>
                {m.label}
              </text>
            </g>
          ))}
        {(violations ?? [])
          .filter((v) => v.atMs >= t0 && v.atMs <= t1)
          .map((v, i) => (
            <g key={v.label + v.atMs}>
              <line className="violation" x1={x(v.atMs)} x2={x(v.atMs)} y1={0} y2={h - 24} />
              <text className="violation-label" x={x(v.atMs) + 4} y={22 + i * 12}>
                {v.label}
              </text>
            </g>
          ))}
        {ticks.map((t) => (
          <text key={t} x={x(t)} y={h - 6} textAnchor="middle">
            {((t - t0) / xUnitMs).toFixed(0)} {xUnit}
          </text>
        ))}
      </svg>
      {compare && (
        <figcaption className="legend">
          <span>
            <span className="sw" style={{ borderColor: "var(--trace)" }} />
            this run
          </span>
          <span>
            <span className="sw" style={{ borderColor: "var(--muted)", borderTopStyle: "dashed" }} />
            comparison
          </span>
        </figcaption>
      )}
    </figure>
  );
}
