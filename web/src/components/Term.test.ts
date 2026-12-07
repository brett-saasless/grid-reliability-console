// @vitest-environment node
import { readdirSync, readFileSync, statSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { GLOSSARY } from "../glossary";

const ROOT = new URL("../", import.meta.url);

function sources(dir: URL): URL[] {
  return readdirSync(dir).flatMap((name) => {
    const u = new URL(name, dir);
    if (statSync(u).isDirectory()) return sources(new URL(`${name}/`, dir));
    return /\.tsx?$/.test(name) && !/\.test\./.test(name) ? [u] : [];
  });
}

describe("<Term id>", () => {
  it("only uses ids that exist in the glossary", () => {
    const ids = new Set(GLOSSARY.map((g) => g.id));
    const bad: string[] = [];
    let used = 0;
    for (const f of sources(ROOT))
      for (const m of readFileSync(f, "utf8").matchAll(/<Term id="([^"]+)"/g)) {
        used++;
        if (!ids.has(m[1] ?? "")) bad.push(`${f.pathname}: ${m[1]}`);
      }
    expect(used).toBeGreaterThan(0);
    expect(bad).toEqual([]);
  });
});
