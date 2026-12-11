#!/usr/bin/env node
/**
 * Copies the SDK skills (`packages/<sdk>/skills/<skill>/`) into the skills the
 * MCP endpoint serves (`apps/api/internal/mcp/skills/`), which the server
 * binary embeds. The packages hold the source; the server holds a copy because
 * `go:embed` reads only files under its own package. A copy whose source is
 * gone is removed. `TestSDKSkillsAreCopiesOfTheirSource` in
 * `apps/api/internal/mcp` fails when the two differ, and names this script.
 *
 * Usage: node scripts/sync-mcp-skills.mjs
 */
import { cpSync, existsSync, readdirSync, rmSync, statSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const served = join(root, "apps/api/internal/mcp/skills");

/** The SDK skills of the repository: skill name to its source directory. */
function sdkSkills() {
  const skills = new Map();
  const packages = join(root, "packages");
  for (const pkg of readdirSync(packages)) {
    const dir = join(packages, pkg, "skills");
    if (!pkg.startsWith("sdk-") || !existsSync(dir)) {
      continue;
    }
    for (const skill of readdirSync(dir)) {
      if (statSync(join(dir, skill)).isDirectory()) {
        skills.set(skill, join(dir, skill));
      }
    }
  }
  return skills;
}

const skills = sdkSkills();
for (const name of readdirSync(served)) {
  if (name.startsWith("zitadel-sdk-") && !skills.has(name)) {
    rmSync(join(served, name), { recursive: true });
  }
}
for (const [name, source] of skills) {
  const target = join(served, name);
  rmSync(target, { recursive: true, force: true });
  cpSync(source, target, { recursive: true });
}
console.log(`Copied ${skills.size} SDK skills into ${served}`);
