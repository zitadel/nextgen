/**
 * Config for `@custom-elements-manifest/analyzer` (`pnpm cem`).
 *
 * `litelement: true` turns on the bundled Lit plugin so `@property()` and
 * `accessor` members become attributes, and the analyzer reads each element's
 * `@fires {CustomEvent<Detail>} name` JSDoc tags natively — those tags on the
 * element classes are the single source of truth for the events and their
 * detail types (the real exported names from `@zitadel/sdk-core` `types.ts` and
 * `src/atoms/events.ts`).
 *
 * {@link emitEventsPlugin} is a completeness guard only: the stock analyzer
 * sees events through `@fires`, so an event dispatched via the
 * `emit(host, "name", …)` helper but never documented with a `@fires` tag
 * would otherwise be missing. The plugin walks those `emit`/`emitThenSettle`
 * calls and registers any name that has no `@fires` tag, so a new emit without
 * a tag still shows up in the manifest (untyped) and trips the drift test. It
 * holds no detail-type strings — types come from `@fires` alone.
 *
 * {@link templatePartsPlugin} records the `part="…"` and `<slot>` names each
 * atom's `html` templates write, as the standard `cssParts` and `slots`
 * fields. The analyzer cannot see them without a `@csspart` or `@slot` JSDoc
 * per name, and a second list would drift from the markup it describes.
 *
 * {@link atomsDataPlugin} writes `packages/config/src/generated/atoms.ts`, the
 * one source the orchestrator, the sanitiser and the `{% atom %}` validator
 * read: each `zl-*` element's attributes, parts, slots and `zl-*` events. It
 * is data only, so the edge-safe config package can import it without Lit.
 *
 * {@link sortModulesPlugin} sorts the modules by `path` so the output is byte
 * identical regardless of the filesystem's directory-traversal order, which
 * differs between machines and CI.
 *
 * `ZITADEL_CEM_OUTDIR` moves the output root. The drift test sets it to a temp
 * directory so checking the committed files never overwrites them.
 */
import { mkdirSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";

const outdir = process.env.ZITADEL_CEM_OUTDIR ?? ".";

/** Where the generated atom data goes, relative to the output root. */
const ATOMS_FILE = "../config/src/generated/atoms.ts";

function emitEventsPlugin() {
  return {
    name: "zitadel-emit-events",
    analyzePhase({ ts, node, moduleDoc }) {
      if (!ts.isCallExpression(node) || !ts.isIdentifier(node.expression)) {
        return;
      }
      if (node.expression.text !== "emit" && node.expression.text !== "emitThenSettle") {
        return;
      }
      const nameArg = node.arguments[1];
      if (!nameArg || !ts.isStringLiteralLike(nameArg)) {
        return;
      }
      let owner = node.parent;
      while (owner && !ts.isClassLike(owner)) {
        owner = owner.parent;
      }
      const declaration = moduleDoc.declarations.find((d) => d.name === owner?.name?.text);
      if (!declaration) {
        return;
      }
      const name = nameArg.text;
      declaration.events ??= [];
      if (!declaration.events.some((event) => event.name === name)) {
        declaration.events.push({ name });
      }
    },
  };
}

/** The text of a tagged template, with each `${…}` replaced by a space. */
function templateText(ts, template) {
  if (ts.isNoSubstitutionTemplateLiteral(template)) {
    return template.text;
  }
  return [template.head.text, ...template.templateSpans.map((span) => span.literal.text)].join(" ");
}

function addUnique(list, name) {
  if (!list.some((entry) => entry.name === name)) {
    list.push({ name });
  }
}

function templatePartsPlugin() {
  return {
    name: "zitadel-template-parts",
    analyzePhase({ ts, node, moduleDoc }) {
      if (!ts.isTaggedTemplateExpression(node) || !ts.isIdentifier(node.tag)) {
        return;
      }
      if (node.tag.text !== "html") {
        return;
      }
      let owner = node.parent;
      while (owner && !ts.isClassLike(owner)) {
        owner = owner.parent;
      }
      const declaration = moduleDoc.declarations.find((d) => d.name === owner?.name?.text);
      if (!declaration) {
        return;
      }
      const markup = templateText(ts, node.template);
      declaration.cssParts ??= [];
      declaration.slots ??= [];
      for (const match of markup.matchAll(/\spart="([^"]*)"/g)) {
        for (const part of match[1].split(/\s+/)) {
          if (part !== "") {
            addUnique(declaration.cssParts, part);
          }
        }
      }
      // `exportparts="inner: outer"` makes the outer name a part of this atom too.
      for (const match of markup.matchAll(/\sexportparts="([^"]*)"/g)) {
        for (const entry of match[1].split(",")) {
          const exported = entry.includes(":") ? entry.split(":")[1] : entry;
          if (exported.trim() !== "") {
            addUnique(declaration.cssParts, exported.trim());
          }
        }
      }
      for (const match of markup.matchAll(/<slot\b([^>]*)>/g)) {
        const named = /\sname="([^"]*)"/.exec(match[1]);
        addUnique(declaration.slots, named ? named[1] : "");
      }
    },
  };
}

function sortedNames(list) {
  return [...new Set((list ?? []).map((entry) => entry.name))].sort();
}

/** Renders one array of the generated object, wrapped when it would pass 100 columns. */
function renderArray(key, values, indent) {
  const pad = " ".repeat(indent);
  const inline = `${pad}${key}: [${values.map((value) => JSON.stringify(value)).join(", ")}],`;
  if (inline.length <= 100) {
    return [inline];
  }
  return [
    `${pad}${key}: [`,
    ...values.map((value) => `${pad}  ${JSON.stringify(value)},`),
    `${pad}],`,
  ];
}

function renderAtoms(atoms) {
  const lines = [
    "// Generated by `pnpm cem` in packages/components from the atom classes.",
    "// Do not edit: change the class or its template, then run `pnpm cem`.",
    "export const ATOMS = {",
  ];
  for (const [tag, atom] of Object.entries(atoms)) {
    lines.push(`  ${JSON.stringify(tag)}: {`);
    lines.push(...renderArray("attributes", atom.attributes, 4));
    lines.push(...renderArray("parts", atom.parts, 4));
    lines.push(...renderArray("slots", atom.slots, 4));
    lines.push(...renderArray("events", atom.events, 4));
    lines.push("  },");
  }
  lines.push("} as const;", "", "export type AtomName = keyof typeof ATOMS;", "");
  return lines.join("\n");
}

function atomsDataPlugin() {
  return {
    name: "zitadel-atoms-data",
    packageLinkPhase({ customElementsManifest }) {
      const atoms = {};
      for (const module of customElementsManifest.modules) {
        for (const declaration of module.declarations ?? []) {
          if (!declaration.tagName?.startsWith("zl-")) {
            continue;
          }
          // Native `change` and `input` are re-dispatched by the atoms too, but
          // they are not the atom's contract, so only `zl-*` events are kept.
          atoms[declaration.tagName] = {
            attributes: sortedNames(declaration.attributes),
            parts: sortedNames(declaration.cssParts),
            slots: sortedNames(declaration.slots),
            events: sortedNames(declaration.events).filter((name) => name.startsWith("zl-")),
          };
        }
      }
      const sorted = Object.fromEntries(Object.entries(atoms).sort(([a], [b]) => (a < b ? -1 : 1)));
      const target = resolve(process.cwd(), outdir, ATOMS_FILE);
      mkdirSync(dirname(target), { recursive: true });
      writeFileSync(target, renderAtoms(sorted));
    },
  };
}

function sortModulesPlugin() {
  return {
    name: "zitadel-sort-modules",
    packageLinkPhase({ customElementsManifest }) {
      customElementsManifest.modules.sort((a, b) =>
        a.path < b.path ? -1 : a.path > b.path ? 1 : 0,
      );
    },
  };
}

export default {
  globs: ["src/**/*.ts"],
  // src/lib holds code that is not an element (the {% atom %} Liquid tag).
  exclude: ["src/**/*.spec.ts", "src/**/*.d.ts", "src/lib/**"],
  outdir,
  // The `"customElements"` field is committed to package.json by hand; keep the
  // analyzer from rewriting it (it would point the field at a test's temp dir).
  packagejson: false,
  litelement: true,
  plugins: [emitEventsPlugin(), templatePartsPlugin(), sortModulesPlugin(), atomsDataPlugin()],
};
