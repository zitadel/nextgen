/**
 * Canonical-form normalizers for the repo-config resource kinds.
 *
 * The sync engine compares `.zitadel/**` files against server responses;
 * the server echoes fields the author never wrote (a connection's
 * `pkce_enabled`), and the meta-schemas declare defaults an author may or may
 * not spell out (`x-audit` on schema properties). Normalizing both sides before hashing or diffing keeps a
 * one-field edit rendering as a one-field diff, and reads a field the file
 * leaves out as the server's default rather than as a change.
 *
 * Normalized bodies are for COMPARISON; uploads send the file as written,
 * and `deploy` never writes a server body back into the file. Comparing
 * without the defaults is sound because the server applies them itself: it
 * decodes a schema into ogen's typed `UserSchema`, which sets `x-audit:
 * false` on every property that omits it, and stores the re-encoded body
 * (`internal/api/schema.go`), so a spelled-out default and an omitted one
 * publish the same revision. `normalize.test.ts` pins every default
 * stripped here to the meta-schema that declares it.
 */

/**
 * Property-level defaults declared by the user-property meta-schema
 * (`api/openapi/endpoints/schemas/user-property.json`). A property that
 * spells one of these out is semantically identical to one that omits it:
 * audit payloads deny by default.
 */
export const USER_PROPERTY_DEFAULTS: Readonly<Record<string, boolean>> = {
  "x-audit": false,
};

/**
 * Field defaults declared by the connection meta-schema
 * (`api/openapi/endpoints/schemas/connection.json`), by block. The server
 * stores a connection with the `oidc` ones spelled out, so the stored body and
 * a file that leaves them out describe the same connection. `oidc.scopes` is
 * not one: its `default` is an editor prefill, and the field is required.
 */
export const CONNECTION_DEFAULTS: Readonly<Record<string, Readonly<Record<string, unknown>>>> = {
  oidc: {
    id_token_mapping: false,
    token_endpoint_auth_method: "client_secret_basic",
    pkce_enabled: true,
  },
  provisioning: { creation: "auto" },
};

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

/**
 * Return a deep copy of an identity provider connection body without the
 * {@link CONNECTION_DEFAULTS} it spells out, so a file that leaves a
 * default to the server and the stored connection that spells it out compare
 * equal. A block that leaves empty (`provisioning: { creation: "auto" }`)
 * goes too, and so does the local-only `$schema` editor pointer, which the
 * platform ignores.
 */
export function normalizeConnectionBody(body: object): object {
  const result = structuredClone(body) as Record<string, unknown>;
  delete result.$schema;
  for (const [block, defaults] of Object.entries(CONNECTION_DEFAULTS)) {
    const value = result[block];
    if (!isPlainObject(value)) {
      continue;
    }
    stripDefaults(value, defaults);
    if (Object.keys(value).length === 0) {
      delete result[block];
    }
  }
  return result;
}

/** Delete every key of `target` that holds exactly its declared default. */
function stripDefaults(
  target: Record<string, unknown>,
  defaults: Readonly<Record<string, unknown>>,
): void {
  for (const [key, defaultValue] of Object.entries(defaults)) {
    if (key in target && JSON.stringify(target[key]) === JSON.stringify(defaultValue)) {
      delete target[key];
    }
  }
}

/**
 * Return a deep copy of a user-schema body with meta-schema property
 * defaults stripped: a property carrying one of the
 * {@link USER_PROPERTY_DEFAULTS} normalizes to one omitting it. Only
 * exact default values are removed; `$id` and every other field pass
 * through untouched. Nested `properties` are descended into, so a leaf
 * of an object property normalizes the same way a top-level one does.
 */
export function normalizeSchemaBody(body: object): object {
  const result = structuredClone(body) as Record<string, unknown>;
  stripPropertyDefaults(result);
  return result;
}

/**
 * Strip {@link USER_PROPERTY_DEFAULTS} from every property of an object
 * schema, descending into nested `properties` so a leaf of an object
 * property normalizes the same way a top-level one does.
 */
function stripPropertyDefaults(schema: Record<string, unknown>): void {
  if (!isPlainObject(schema.properties)) {
    return;
  }
  for (const property of Object.values(schema.properties)) {
    if (!isPlainObject(property)) {
      continue;
    }
    for (const [key, defaultValue] of Object.entries(USER_PROPERTY_DEFAULTS)) {
      if (property[key] === defaultValue) {
        delete property[key];
      }
    }
    stripPropertyDefaults(property);
  }
}
