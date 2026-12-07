// @vitest-environment node
import { readdirSync, readFileSync, statSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { BACKUP_LINE } from "./copy";
const SRC = new URL(".", import.meta.url).pathname.replace(/\/$/, "");
const ASSERTING = /\b(in reality|in real life|the real company|actually works|how they run|we know that)\b/i;

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const p = `${dir}/${name}`;
    return statSync(p).isDirectory() ? walk(p) : [p];
  });
}

describe("model framing", () => {
  it("pins BACKUP_LINE", () => {
    expect(BACKUP_LINE).toBe(
      "In this model, the battery is the backup power source; there is no diesel generator.",
    );
    expect(BACKUP_LINE.startsWith("In this model,")).toBe(true);
  });
  it("Commissioning uses BACKUP_LINE", () => {
    expect(readFileSync(`${SRC}/pages/Commissioning.tsx`, "utf8")).toContain("{BACKUP_LINE}");
  });
  it("no source file asserts how a real company works", () => {
    const files = walk(SRC).filter((f) => /\.(tsx?|css|json)$/.test(f) && !/\.test\.tsx?$/.test(f));
    expect(files.length).toBeGreaterThan(0);
    expect(files.filter((f) => ASSERTING.test(readFileSync(f, "utf8")))).toEqual([]);
  });
});
