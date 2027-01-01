import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { PublishSchemaBody as CreateSchemaBodySchema } from "@zitadel/api/generated/endpoints/zitadelNextGen.zod";

import type { PublishSchemaBody } from "@zitadel/api/generated/model";

import defaultHumanUserSchemaTemplate from "../defaults/default-human-user.json" with {
  type: "json",
};

export {
  brandingReadmeContent,
  policiesReadmeContent,
  schemasReadmeContent,
} from "./readmes.js";
import { DEFAULT_BUILTIN_SCHEMA_BASE } from "./builtin-schema-base.js";

export { DEFAULT_BUILTIN_SCHEMA_BASE };
export const DEFAULT_SCHEMA_CONFIG_PATH = ".zitadel/schemas/default-human-user.json";
export const DEFAULT_BRANDING_CONFIG_PATH = ".zitadel/branding/branding.json";
export const DEFAULT_BRANDING_TEMPLATE_PATH = ".zitadel/branding/login.liquid";

/**
 * Widget-template starting points `zitadel branding eject --design <name>`
 * scaffolds into `.zitadel/branding/` (`project create` never does, #1039). Only
 * widget structure belongs here: `centered` is the bundled default card and
 * `minimal` the same form without card chrome. Page layouts (the former
 * `split`, `split-right`, `hero`) were page chrome and live in the embedding
 * application instead; revisions already published from them keep rendering
 * (see docs/design/branding/customization-strategy.md). Add a design here
 * only when it changes the widget's structure, not the page around it.
 */
export const BRANDING_DESIGNS = ["centered", "minimal"] as const;

export type BrandingDesign = (typeof BRANDING_DESIGNS)[number];

export const DEFAULT_BRANDING_DESIGN: BrandingDesign = "centered";

/**
 * Descriptor `layout` each design's `branding.json` carries. Both shipped
 * designs are widget structure and carry `centered`; the wire enum still has
 * `split` for revisions published from the retired page-layout designs
 * (#1039), which no catalog entry produces any more.
 */
const DESIGN_LAYOUTS: Record<BrandingDesign, "centered"> = {
  centered: "centered",
  minimal: "centered",
};

export type DefaultBrandingConfig = {
  /** The `.zitadel/branding/branding.json` descriptor body (sans `$schema`). */
  branding: {
    layout: "centered";
    /** A `$file` reference to the sibling template; the CLI inlines it before publishing. */
    liquid_template: { $file: string };
  };
  /** The `.zitadel/branding/login.liquid` template content. */
  template: string;
};

/**
 * Renders the scaffold files for a branding design. The `centered` template
 * is a drift-tested copy of the bundled default in `@zitadel/components`;
 * `minimal` is an authored variant of it.
 */
export function getDefaultBrandingConfig(
  design: string = DEFAULT_BRANDING_DESIGN,
): DefaultBrandingConfig {
  if (!Object.hasOwn(DESIGN_LAYOUTS, design)) {
    throw new Error(
      `unknown branding design ${JSON.stringify(design)} (known designs: ${BRANDING_DESIGNS.join(", ")})`,
    );
  }
  const known = design as BrandingDesign;
  return {
    branding: {
      layout: DESIGN_LAYOUTS[known],
      liquid_template: { $file: "./login.liquid" },
    },
    template: readFileSync(packageFilePath(`../defaults/branding/${known}/login.liquid`), "utf8"),
  };
}

/**
 * Resolves a package-relative file to a real filesystem path. Vite-driven
 * runtimes (vitest in dependent packages) rewrite `import.meta.url` to a
 * `/@fs/...` URL, which `fileURLToPath` passes through verbatim — strip the
 * prefix so `readFileSync` gets an actual path.
 */
function packageFilePath(relative: string): string {
  const path = fileURLToPath(new URL(relative, import.meta.url));
  return path.startsWith("/@fs/") ? path.slice("/@fs".length) : path;
}

/**
 * *Who* signs in (#448), which decides the profile fields the schema collects.
 * `minimal` is the default and never blocks non-interactive runs.
 */
export const SETUP_USE_CASES = ["minimal", "consumer", "business"] as const;

export type SetupUseCase = (typeof SETUP_USE_CASES)[number];

export const DEFAULT_SETUP_USE_CASE: SetupUseCase = "minimal";

/**
 * Fields each use case collects, in register/display order. `email` is
 * always first and stays the only required property; the rest are optional
 * profile attributes a sign-up asks for. `givenName`/`familyName` are the attributes the backend reads for a user's identity
 * (`internal/domain/user.go`); `companyName` is stored as a plain user
 * attribute today — there is no org/team model behind it yet.
 */
const USE_CASE_FIELDS: Record<SetupUseCase, readonly string[]> = {
  minimal: ["email"],
  consumer: ["email", "givenName", "familyName"],
  business: ["email", "givenName", "familyName", "companyName"],
};

/**
 * JSON-Schema bodies for the optional profile fields the CLI composes in per
 * use case. The shipped templates are an email-only baseline (shared verbatim
 * with the Go server fallback), so this catalog owns every field beyond
 * `email`. Authored in the templates' style — no `x-claim`, since the backend
 * maps identity by attribute name and the user-property meta-schema defines no
 * claim keyword. `givenName`/`familyName` are the attributes the backend reads
 * for a user's identity (`internal/domain/user.go`).
 */
const EXTRA_FIELD_BODIES: Record<string, Record<string, unknown>> = {
  givenName: {
    type: "string",
    maxLength: 50,
    description: "The user's given (first) name.",
  },
  familyName: {
    type: "string",
    maxLength: 50,
    description: "The user's family (last) name.",
  },
  companyName: {
    type: "string",
    maxLength: 200,
    description: "The user's company name.",
  },
};

function useCaseFields(useCase: string): readonly string[] {
  // Own-property check: indexing a plain object with an arbitrary string would
  // let "__proto__"/"constructor" resolve through the prototype chain and
  // bypass the unknown-use-case error.
  if (!Object.hasOwn(USE_CASE_FIELDS, useCase)) {
    throw new Error(
      `unknown setup use case ${JSON.stringify(useCase)} (known use cases: ${SETUP_USE_CASES.join(", ")})`,
    );
  }
  return USE_CASE_FIELDS[useCase as SetupUseCase];
}

/**
 * The body for one use-case field: reuse the template's authored body when it
 * has one (so composed schemas match the shipped defaults for shared fields),
 * else the extra catalog, else a generic editable string so composition stays
 * total for any field a future use case introduces.
 */
function fieldBody(
  field: string,
  templateProps: Record<string, Record<string, unknown>>,
): Record<string, unknown> {
  if (Object.hasOwn(templateProps, field)) {
    return { ...templateProps[field] };
  }
  if (Object.hasOwn(EXTRA_FIELD_BODIES, field)) {
    return { ...EXTRA_FIELD_BODIES[field] };
  }
  return { type: "string", description: `The user's ${field}.` };
}

/**
 * The fields a user's display name is made of, in order. A schema designates
 * those its use case collects as `x-display`, so a session names the user
 * ("Ada Lovelace") rather than leaving the app only their email.
 */
const DISPLAY_FIELDS = ["givenName", "familyName"];

/**
 * Narrow a rendered schema to the chosen use case: keep the template's
 * header and `x-auth-methods`, but replace `properties`/`required` with the
 * use case's field set, which a sign-up asks for in that order (`x-sign-up`),
 * and designate its name fields as `x-display`. `email` is the sole required
 * property.
 */
function applyUseCaseToSchema(
  schema: Record<string, unknown>,
  useCase: string,
): Record<string, unknown> {
  const templateProps = (schema.properties ?? {}) as Record<string, Record<string, unknown>>;
  const fields = useCaseFields(useCase);
  const properties: Record<string, unknown> = {};
  for (const field of fields) {
    properties[field] = fieldBody(field, templateProps);
  }
  const display = DISPLAY_FIELDS.filter((field) => fields.includes(field));
  return {
    ...schema,
    required: ["email"],
    properties,
    ...(display.length > 0 ? { "x-display": display } : {}),
    // Without the list a sign-up asks for the required ones, which is email.
    ...(fields.length > 1 ? { "x-sign-up": [...fields] } : {}),
  };
}

export type DefaultConfigRenderOptions = {
  builtinSchemaBase?: string;
  userSchemaUrl?: string;
  /** Which field set to collect; defaults to {@link DEFAULT_SETUP_USE_CASE}. */
  useCase?: string;
};

export function defaultHumanUserSchemaUrl(builtinSchemaBase = DEFAULT_BUILTIN_SCHEMA_BASE): string {
  return `${trimTrailingSlash(builtinSchemaBase)}/default-human-user.json`;
}

/** A user schema document, as the create body carries one rather than a URL. */
export type UserSchemaDocument = Extract<PublishSchemaBody, { kind: "user-schema" }>;

/**
 * The default human user schema: a create body, plus the template's `$id`, the
 * document URI that names the schema in a file. An inline schema in a release
 * bundle must not declare one; {@link getDefaultHumanUserSchemaBody} leaves it
 * off.
 */
export function getDefaultHumanUserSchema(
  options: DefaultConfigRenderOptions = {},
): UserSchemaDocument & { $id: string } {
  const builtinSchemaBase = trimTrailingSlash(
    options.builtinSchemaBase ?? DEFAULT_BUILTIN_SCHEMA_BASE,
  );
  const rendered = renderTemplate(defaultHumanUserSchemaTemplate, {
    SERVER_URL: builtinSchemaBase,
    USER_SCHEMA_URL: options.userSchemaUrl ?? defaultHumanUserSchemaUrl(builtinSchemaBase),
  }) as Record<string, unknown>;
  const schema = applyUseCaseToSchema(rendered, options.useCase ?? DEFAULT_SETUP_USE_CASE);
  assertUserSchemaDocument(schema);
  return schema;
}

/**
 * Holds a rendered template to the user schema document the create body takes,
 * with the `$id` it names itself by, so a template edit that breaks it fails
 * here rather than when the server refuses the create.
 */
function assertUserSchemaDocument(
  schema: Record<string, unknown>,
): asserts schema is UserSchemaDocument & { $id: string } {
  const checked = CreateSchemaBodySchema.safeParse(schema);
  if (!checked.success || schema.kind !== "user-schema" || typeof schema.$id !== "string") {
    throw new Error(
      `the default human user schema template is not a user schema document: ${
        checked.success
          ? "it needs kind user-schema and a $id"
          : checked.error.issues
              .map((issue) => `${issue.path.join(".") || "(root)"} ${issue.message}`)
              .join("; ")
      }`,
    );
  }
}

/**
 * The default human user schema without the template's `$id`: as an inline
 * schema in a release bundle must be, and as a schema created with a URI the
 * server assigns.
 */
export function getDefaultHumanUserSchemaBody(
  options: DefaultConfigRenderOptions = {},
): UserSchemaDocument {
  const { $id: _templateId, ...body } = getDefaultHumanUserSchema(options);
  void _templateId;
  return body;
}

function renderTemplate(value: unknown, replacements: Record<string, string>): unknown {
  if (Array.isArray(value)) {
    return value.map((item) => renderTemplate(item, replacements));
  }
  if (value !== null && typeof value === "object") {
    return Object.fromEntries(
      Object.entries(value).map(([key, item]) => [key, renderTemplate(item, replacements)]),
    );
  }
  if (typeof value === "string") {
    return value.replaceAll(/\$\{([A-Z_]+)\}/g, (match, name: string) => {
      return replacements[name] ?? match;
    });
  }
  return value;
}

function trimTrailingSlash(value: string): string {
  let trimmed = value;
  while (trimmed.endsWith("/")) {
    trimmed = trimmed.slice(0, -1);
  }
  return trimmed;
}
