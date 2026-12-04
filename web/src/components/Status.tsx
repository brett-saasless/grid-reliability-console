import type { ReactNode } from "react";
import { useWorkspace } from "../store";
import type { Severity } from "../types";

type Shape = "check" | "dot" | "square" | "tri" | "ring";
type GlyphColor = "green" | "amber" | "red" | "grey";

// Severity tones for chips and attention rows: crit = act now, warn = needs
// attention soon, info = being handled, ok = fine.
export type Tone = "crit" | "warn" | "info" | "ok" | "";

// Status: a chip with a shape glyph and the plain word on a tinted ground.
// Shape and word carry the meaning; colour only speeds up the scan.
const statusGroups: [Shape, GlyphColor, string[]][] = [
  [
    "check",
    "green",
    [
      "pass",
      "confirmed",
      "validated",
      "validated-commissioning",
      "validated-disturbance",
      "evidenced",
      "meets target",
      "ok",
      "completed",
      "done",
      "promoted",
      "current",
      "clear",
      "reproduced",
    ],
  ],
  ["dot", "green", ["ready", "ran"]],
  ["dot", "amber", ["in-progress", "proposed", "slowed", "ticket", "pending", "running", "blast-radius"]],
  ["tri", "amber", ["stale", "below target"]],
  ["ring", "amber", ["imported-unconfirmed", "awaiting-confirmation", "unverified-only", "unverified"]],
  ["ring", "grey", ["inconclusive", "not-triggered", "no data", "draft", "planned", "hypothesis"]],
  [
    "square",
    "red",
    [
      "fail",
      "refused",
      "gap",
      "held",
      "exhausted",
      "page",
      "unvalidated",
      "aborted",
      "active",
      "not reproduced",
    ],
  ],
];
const statusStyle = new Map(
  statusGroups.flatMap(([shape, color, names]) => names.map((n) => [n, { shape, color }] as const)),
);
const colorTone: Record<GlyphColor, Tone> = { green: "ok", amber: "warn", red: "crit", grey: "" };
const toneShape: Record<Tone, Shape> = { crit: "square", warn: "tri", ok: "check", info: "ring", "": "dot" };

export const severityTone: Record<Severity, Tone> = { catastrophic: "crit", critical: "warn", marginal: "" };

// Glyph draws a status shape; "current" takes the colour of the surrounding text.
export function Glyph({ shape, color }: { shape: Shape; color: GlyphColor | "current" }) {
  const cls = color === "current" ? "glyph" : `glyph g-${color}`;
  const stroke = color === "current" ? "currentColor" : `var(--${color === "grey" ? "muted" : color})`;
  switch (shape) {
    case "check":
      return (
        <svg className={cls} viewBox="0 0 10 10" aria-hidden="true">
          <path d="M1 5.2 4 8 9 1.8" strokeWidth="2" style={{ stroke, fill: "none" }} />
        </svg>
      );
    case "square":
      return (
        <svg className={cls} viewBox="0 0 10 10" aria-hidden="true">
          <rect x="1" y="1" width="8" height="8" />
        </svg>
      );
    case "tri":
      return (
        <svg className={cls} viewBox="0 0 10 10" aria-hidden="true">
          <path d="M5 0.5 9.5 9.5h-9z" />
        </svg>
      );
    case "ring":
      return (
        <svg className={cls} viewBox="0 0 10 10" aria-hidden="true">
          <circle cx="5" cy="5" r="3.6" strokeWidth="1.6" style={{ stroke, fill: "none" }} />
        </svg>
      );
    case "dot":
      return (
        <svg className={cls} viewBox="0 0 10 10" aria-hidden="true">
          <circle cx="5" cy="5" r="4" />
        </svg>
      );
  }
}

export function Chip({
  tone,
  shape,
  children,
  large,
}: {
  tone: Tone;
  shape?: Shape;
  children: ReactNode;
  large?: boolean;
}) {
  return (
    <span className={`chip ${tone}${large ? " lg" : ""}`}>
      <Glyph shape={shape ?? toneShape[tone]} color="current" />
      <span>{children}</span>
    </span>
  );
}

export function Status({ s, label }: { s: string; label?: string }) {
  const style = statusStyle.get(s) ?? { shape: "dot", color: "grey" };
  return (
    <Chip tone={colorTone[style.color]} shape={style.shape}>
      {label ?? s.replace(/-/g, " ")}
    </Chip>
  );
}

export const tierName = (tier: string) => (tier === "gameday" ? "GameDay" : tier.replace("-", " "));

export function Tier({ t }: { t: string }) {
  const shape = t === "simulation-only" ? "square" : t === "gameday" ? "tri" : "dot";
  return (
    <Chip tone="" shape={shape}>
      {tierName(t)}
    </Chip>
  );
}

// StaleFlag marks an item whose analysis is out of date, with the reasons
// in its tooltip.
export function StaleFlag({ id }: { id: string }) {
  const { derived } = useWorkspace();
  const reasons = derived.stale[id];
  if (!reasons) return null;
  return (
    <span title={reasons.join("; ")}>
      <Status s="stale" />
    </span>
  );
}
