import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { createRequire } from "node:module";
import { basename, join } from "node:path";

import { describe, expect, it } from "vitest";

import { DISPATCHED_EVENTS } from "./events.js";

// Resolved from the package cwd, not `import.meta.url`: vite rewrites module
// URLs under jsdom (same convention as events.spec.ts). `cem analyze` reads the
// element sources and the committed outputs are its results, so regenerating
// here and diffing proves the checked-in files are current. It fails the moment
// an element gains a property, a part, a slot or an event without `pnpm cem`
// being rerun.
const root = process.cwd();
const cem = createRequire(join(root, "noop.js")).resolve(
  "@custom-elements-manifest/analyzer/cem.js",
);
const ATOMS_RELATIVE = join("..", "config", "src", "generated", "atoms.ts");

interface Declaration {
  readonly tagName?: string;
  readonly events?: readonly { readonly name: string }[];
}
interface Manifest {
  readonly modules: readonly { readonly declarations?: readonly Declaration[] }[];
}

function declarations(manifest: Manifest): Declaration[] {
  return manifest.modules.flatMap((module) => [...(module.declarations ?? [])]);
}

function parse(file: string): Manifest {
  const manifest: Manifest = JSON.parse(readFileSync(file, "utf8"));
  return manifest;
}

interface Regenerated {
  readonly manifest: Manifest;
  readonly atoms: string;
}

function regenerate(): Regenerated {
  // `ZITADEL_CEM_OUTDIR` moves both outputs into a temp tree that mirrors the
  // repository: the manifest under `components/`, the atom data beside it under
  // `config/`, so the committed files are never touched.
  const out = mkdtempSync(join(root, ".cem-"));
  try {
    execFileSync(process.execPath, [cem, "analyze"], {
      cwd: root,
      env: { ...process.env, ZITADEL_CEM_OUTDIR: join(basename(out), "components") },
    });
    return {
      manifest: parse(join(out, "components", "custom-elements.json")),
      atoms: readFileSync(join(out, "config", "src", "generated", "atoms.ts"), "utf8"),
    };
  } finally {
    rmSync(out, { recursive: true, force: true });
  }
}

const committed = parse(join(root, "custom-elements.json"));
const committedAtoms = readFileSync(join(root, ATOMS_RELATIVE), "utf8");

describe("custom-elements.json and generated atoms", () => {
  const regenerated = regenerate();

  it("is up to date with the element sources", () => {
    expect(committed).toEqual(regenerated.manifest);
  });

  it("generates the atom data from the same run", () => {
    expect(committedAtoms).toBe(regenerated.atoms);
  });

  it("declares every orchestrator element", () => {
    const tags = declarations(committed)
      .map((declaration) => declaration.tagName)
      .filter((tag): tag is string => tag !== undefined);
    expect(tags).toEqual(
      expect.arrayContaining(["zitadel-login", "zitadel-logout", "zitadel-session"]),
    );
  });

  it("declares every dispatched widget event", () => {
    const events = new Set(
      declarations(committed).flatMap((declaration) =>
        (declaration.events ?? []).map((event) => event.name),
      ),
    );
    for (const event of DISPATCHED_EVENTS) {
      expect(events.has(event)).toBe(true);
    }
    for (const event of ["zl-submit", "zl-input", "zl-change", "zl-dismiss", "zl-sso-select"]) {
      expect(events.has(event)).toBe(true);
    }
  });
});
