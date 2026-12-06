// Minimal typing for the one Node call the seed-fixture test makes; the web
// project does not depend on @types/node.
declare module "node:fs" {
  export function readFileSync(path: URL | string, encoding: "utf8"): string;
}
