import { useMemo, useRef } from "react";

export interface GNode {
  id: string;
  label: string;
  sub?: string;
  layer: number;
  dashed?: boolean;
}
export interface GEdge {
  id: string;
  from: string;
  to: string;
  label?: string;
  dashed?: boolean;
}

// Layered graph: a small headless layout (layer → row, order → column) drawn
// as plain SVG. Nodes are focusable; arrow keys move between them, Enter selects.
export function LayeredGraph({
  nodes,
  edges,
  selected,
  onSelect,
  colW = 190,
  rowH = 92,
  label,
}: {
  nodes: GNode[];
  edges: GEdge[];
  selected?: string;
  onSelect: (id: string) => void;
  colW?: number;
  rowH?: number;
  label: string;
}) {
  const refs = useRef<Record<string, SVGGElement | null>>({});
  const layout = useMemo(() => {
    const layers = new Map<number, GNode[]>();
    nodes.forEach((n) => layers.set(n.layer, [...(layers.get(n.layer) ?? []), n]));
    const rows = [...layers.entries()].sort(([a], [b]) => a - b).map(([, row]) => row);
    const maxCols = Math.max(1, ...rows.map((l) => l.length));
    const pos: Record<string, { x: number; y: number; row: number; col: number }> = {};
    rows.forEach((l, row) => {
      const offset = ((maxCols - l.length) * colW) / 2;
      l.forEach((n, col) => (pos[n.id] = { x: 16 + offset + col * colW, y: 16 + row * rowH, row, col }));
    });
    return { pos, rows, width: maxCols * colW + 32, height: rows.length * rowH + 24 };
  }, [nodes, colW, rowH]);
  const W = colW - 24,
    H = 44;
  const move = (id: string, dir: string) => {
    const p = layout.pos[id];
    let target: GNode | undefined;
    if (dir === "ArrowLeft") target = layout.rows[p.row][p.col - 1];
    if (dir === "ArrowRight") target = layout.rows[p.row][p.col + 1];
    if (dir === "ArrowUp" || dir === "ArrowDown") {
      const r = layout.rows[p.row + (dir === "ArrowUp" ? -1 : 1)];
      if (r)
        target = r.reduce(
          (best, n) =>
            Math.abs(layout.pos[n.id].x - p.x) < Math.abs(layout.pos[best.id].x - p.x) ? n : best,
          r[0],
        );
    }
    if (target) refs.current[target.id]?.focus();
  };
  return (
    <div className="graph">
      <svg width={layout.width} height={layout.height} role="group" aria-label={label}>
        <defs>
          <marker
            id="arr"
            viewBox="0 0 10 10"
            refX="9"
            refY="5"
            markerWidth="7"
            markerHeight="7"
            orient="auto-start-reverse"
          >
            <path d="M0 0 10 5 0 10z" fill="var(--muted)" />
          </marker>
        </defs>
        {edges.map((e) => {
          const a = layout.pos[e.from],
            b = layout.pos[e.to];
          if (!a || !b) return null;
          const down = b.y >= a.y;
          const off = e.dashed ? 18 : -18;
          const x1 = a.x + W / 2 + off,
            x2 = b.x + W / 2 + off;
          const y1 = down ? a.y + H : a.y,
            y2 = down ? b.y : b.y + H;
          const same = a.row === b.row;
          const d = same
            ? `M${a.x + W},${a.y + H / 2} L${b.x},${b.y + H / 2}`
            : `M${x1},${y1} C${x1},${(y1 + y2) / 2} ${x2},${(y1 + y2) / 2} ${x2},${y2}`;
          return (
            <g key={e.id}>
              <path className={`edge ${e.dashed ? "fb" : ""}`} d={d} markerEnd="url(#arr)" />
              {e.label && (
                <text
                  className="elabel"
                  x={same ? (a.x + W + b.x) / 2 - 12 : x1 + (x2 - x1) * 0.25 + 4}
                  y={same ? a.y + H / 2 - 4 : y1 + (y2 - y1) * 0.3}
                >
                  <title>{e.label}</title>
                  {e.id}
                </text>
              )}
            </g>
          );
        })}
        {nodes.map((n) => {
          const p = layout.pos[n.id];
          return (
            <g
              key={n.id}
              ref={(el) => {
                refs.current[n.id] = el;
              }}
              className={`node ${n.dashed ? "ot" : ""} ${selected === n.id ? "sel" : ""}`}
              transform={`translate(${p.x},${p.y})`}
              tabIndex={0}
              role="button"
              aria-pressed={selected === n.id}
              onClick={() => onSelect(n.id)}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  onSelect(n.id);
                } else if (e.key.startsWith("Arrow")) {
                  e.preventDefault();
                  move(n.id, e.key);
                }
              }}
            >
              <title>{`${n.id} ${n.label}${n.sub ? ", " + n.sub : ""}`}</title>
              <rect width={W} height={H} rx={4} />
              <text x={8} y={17} className="mono" style={{ fontFamily: "var(--mono)", fontSize: 11 }}>
                {n.id}
              </text>
              <text x={8} y={33}>
                {n.label.length > 24 ? n.label.slice(0, 23) + "…" : n.label}
              </text>
              {n.sub && (
                <text x={W - 6} y={17} textAnchor="end" style={{ fontSize: 10.5, fill: "var(--muted)" }}>
                  {n.sub}
                </text>
              )}
            </g>
          );
        })}
      </svg>
    </div>
  );
}
