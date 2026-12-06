import { describe, expect, it } from "vitest";

// \bDR\b is case-sensitive; the other terms are not.
const oldDR = /\bDR\b/;
// The names are spelled backwards here (as in Plant Desk's testing/bannedNames.ts) so this file
// does not itself match the plain name grep over web/src.
const NAMES = ["surrev", "wolfrewop", "dirgilibats", "tsoobyticapac", "tsoobrepyh"].map((w) =>
  [...w].reverse().join(""),
);
const oldRest = new RegExp(`demand[- ]response|chilled|${NAMES.join("|")}|\\bPU[xCN]\\b`, "i");

type Files = Record<string, string>;
// Test files are skipped: they quote the old terms on purpose.
const sources = Object.fromEntries(
  Object.entries(
    import.meta.glob<string>("./**/*.{ts,tsx}", { query: "?raw", import: "default", eager: true }),
  ).filter(([n]) => !/\.test\.tsx?$/.test(n)),
) as Files;
const pages = import.meta.glob<string>("../public/**/*.html", {
  query: "?raw",
  import: "default",
  eager: true,
}) as Files;

function scan(files: Files): string[] {
  const hits: string[] = [];
  for (const [f, text] of Object.entries(files)) {
    text.split("\n").forEach((line: string, i: number) => {
      if (oldDR.test(line) || oldRest.test(line)) hits.push(`${f}:${i + 1}: ${line.trim()}`);
    });
  }
  return hits;
}

describe("public terms", () => {
  it("has files to scan", () => {
    expect(Object.keys(sources).length).toBeGreaterThan(10);
    expect(Object.keys(pages).length).toBeGreaterThan(0);
  });
  it("source files use no old terms", () => {
    expect(scan(sources)).toEqual([]);
  });
  it("public html pages use no old terms", () => {
    expect(scan(pages)).toEqual([]);
  });
});

// Three lines pass 1 missed (Brett, 2026-12-05), said the same way as Plant Desk.
describe("carried-over spec lines", () => {
  const copy = sources["./copy.ts"] ?? "";
  it("the console states the full-request line where a flexibility request runs", () => {
    expect(copy).toContain(
      "This console tests a full request: grid draw to zero in under a minute. Plant Desk's recorded requests ask for part of the site's load (35–90 MW).",
    );
    expect(sources["./pages/Experiments.tsx"]).toContain("{FULL_REQUEST_LINE}");
  });
  it("the console's ladder description says tenants decide which work can wait", () => {
    expect(copy).toContain('"Tenants decide which work can wait"');
    expect(sources["./pages/Commissioning.tsx"]).toContain("{LADDER_PHRASE}");
  });
  it("the console's ladder prose caps opportunistic load first, as the twin does", () => {
    // Whitespace-normalized: the JSX text wraps across source lines.
    const text = (sources["./pages/Commissioning.tsx"] ?? "").replace(/\s+/g, " ");
    expect(text).toContain(
      "(opportunistic load capped first, then the cooling-water setpoint, then server power caps on flexible load)",
    );
    expect(text).not.toContain("(cooling-water setpoint, then server power caps on flexible load)");
  });
  it("Cooling-water tank renders nowhere in the console", () => {
    const hits = [...Object.entries(sources), ...Object.entries(pages)].filter(([, t]) =>
      t.includes("Cooling-water tank"),
    );
    expect(hits.map(([f]) => f)).toEqual([]);
  });
});
