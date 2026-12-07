// Test-only: the names the console must never show. Spelled backwards here so this file, and the
// tests that use it, do not themselves match a plain grep for the names.
const WORDS = ["surrev", "wolfrewop", "dirgilibats", "tsoobyticapac", "tsoobrepyh"].map((w) =>
  [...w].reverse().join(""),
);

/** Case-insensitive: any of the names, or the PU product codes as whole words. */
export const BANNED_NAMES = new RegExp(`${WORDS.join("|")}|\\bPU[xCN]\\b`, "i");
