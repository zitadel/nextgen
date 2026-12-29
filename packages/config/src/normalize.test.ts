import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import {
  CONNECTION_DEFAULTS,
  normalizeConnectionBody,
  normalizeSchemaBody,
  USER_PROPERTY_DEFAULTS,
} from "./normalize";

/**
 * A meta-schema from the source tree. The default constants ship in the
 * package, but their values are spec facts owned by api/openapi: drift means
 * the meta-schema changed and the normalizer must follow.
 */
function metaSchema(name: string): Record<string, unknown> {
  return JSON.parse(
    readFileSync(join(__dirname, "../../../apps/api/api/openapi/endpoints/schemas", name), "utf8"),
  ) as Record<string, unknown>;
}

/** Every `default` the given meta-schema properties declare, by property name. */
function declaredDefaults(
  properties: Record<string, { default?: unknown }> | undefined,
): Record<string, unknown> {
  return Object.fromEntries(
    Object.entries(properties ?? {})
      .filter(([, property]) => "default" in property)
      .map(([name, property]) => [name, property.default]),
  );
}

describe("normalizeConnectionBody", () => {
  const authored = {
    $schema: "../meta/connection.json",
    slug: "google",
    protocol: "oidc",
    display_name: "Google",
    oidc: {
      issuer: "https://accounts.google.com",
      client_id: "${{ GOOGLE_CLIENT_ID }}",
      client_secret: "${{ GOOGLE_CLIENT_SECRET }}",
      scopes: ["openid", "profile", "email"],
    },
  };

  it("reads a stored connection that spells out the defaults as the file that leaves them out", () => {
    const stored = {
      slug: "google",
      protocol: "oidc",
      display_name: "Google",
      provisioning: { creation: "auto" },
      oidc: {
        ...authored.oidc,
        id_token_mapping: false,
        pkce_enabled: true,
        token_endpoint_auth_method: "client_secret_basic",
      },
    };

    expect(normalizeConnectionBody(stored)).toEqual(normalizeConnectionBody(authored));
  });

  it("keeps a value that is not the default", () => {
    const body = {
      ...authored,
      provisioning: { creation: "disabled" },
      oidc: {
        ...authored.oidc,
        pkce_enabled: false,
        token_endpoint_auth_method: "client_secret_post",
      },
    };
    const { $schema: _pointer, ...expected } = body;

    expect(normalizeConnectionBody(body)).toEqual(expected);
  });

  it("keeps the scopes, whose default is only an editor prefill", () => {
    expect(normalizeConnectionBody(authored)).toHaveProperty("oidc.scopes", [
      "openid",
      "profile",
      "email",
    ]);
  });

  it("does not mutate its input and is idempotent", () => {
    const body = structuredClone({ ...authored, oidc: { ...authored.oidc, pkce_enabled: true } });
    const once = normalizeConnectionBody(body);

    expect(body.oidc.pkce_enabled).toBe(true);
    expect(normalizeConnectionBody(once)).toEqual(once);
  });

  it("matches the defaults declared by the connection meta-schema", () => {
    const properties = metaSchema("connection.json").properties as Record<
      string,
      { properties?: Record<string, { default?: unknown }> }
    >;
    const { scopes: _prefill, ...oidc } = declaredDefaults(properties.oidc?.properties);

    expect({
      oidc,
      provisioning: declaredDefaults(properties.provisioning?.properties),
    }).toEqual(CONNECTION_DEFAULTS);
  });
});

describe("normalizeSchemaBody", () => {
  it("strips exact meta-schema defaults from properties", () => {
    const normalized = normalizeSchemaBody({
      objectType: "human-user",
      properties: {
        email: { type: "string", "x-audit": false },
        givenName: { type: "string" },
      },
    });
    expect(normalized).toEqual({
      objectType: "human-user",
      properties: {
        email: { type: "string" },
        givenName: { type: "string" },
      },
    });
  });

  // A leaf of an object property normalizes the same way a top-level one
  // does, or its defaults would read as a permanent diff.
  it("strips defaults from nested properties too", () => {
    const normalized = normalizeSchemaBody({
      properties: {
        address: {
          type: "object",
          "x-audit": false,
          properties: {
            street: { type: "string", "x-audit": false },
            city: { type: "string", "x-audit": true },
          },
        },
      },
    });
    expect(normalized).toEqual({
      properties: {
        address: {
          type: "object",
          properties: {
            street: { type: "string" },
            city: { type: "string", "x-audit": true },
          },
        },
      },
    });
  });

  it("keeps non-default values", () => {
    const body = {
      properties: {
        email: { type: "string", "x-audit": true },
      },
    };
    expect(normalizeSchemaBody(body)).toEqual(body);
  });

  it("keeps native keywords the dialect declares no default for", () => {
    const body = { properties: { secret: { type: "string", writeOnly: false } } };
    expect(normalizeSchemaBody(body)).toEqual(body);
  });

  it("keeps $id and schema-level fields untouched", () => {
    const body = {
      $id: "https://example.test/schemas/human.json",
      objectType: "human-user",
      "x-auth-methods": { password: { enabled: true } },
      required: ["email"],
      properties: { email: { type: "string" } },
    };
    expect(normalizeSchemaBody(body)).toEqual(body);
  });

  it("does not mutate its input and is idempotent", () => {
    const body = { properties: { email: { type: "string", "x-audit": false } } };
    const once = normalizeSchemaBody(body);
    expect(body).toEqual({ properties: { email: { type: "string", "x-audit": false } } });
    expect(normalizeSchemaBody(once)).toEqual(once);
  });

  // The caller hands the same parsed object to the upload payload, so a
  // descent that stripped in place would delete nested defaults out of what
  // gets published. The flat test above never reaches the recursion.
  it("does not mutate a nested input and is idempotent", () => {
    const nested = () => ({
      properties: {
        address: {
          type: "object",
          properties: { street: { type: "string", "x-audit": false } },
        },
      },
    });
    const body = nested();
    const once = normalizeSchemaBody(body);
    expect(body).toEqual(nested());
    expect(normalizeSchemaBody(once)).toEqual(once);
  });

  it("matches the defaults declared by the user-property meta-schema", () => {
    // Source-tree pin: the constant ships in the package, but its values are
    // spec facts owned by api/openapi. Drift here means the meta-schema
    // changed and the normalizer must follow.
    const metaSchema = JSON.parse(
      readFileSync(
        join(__dirname, "../../../apps/api/api/openapi/endpoints/schemas/user-property.json"),
        "utf8",
      ),
    ) as { properties: Record<string, { default?: unknown }> };

    for (const [key, defaultValue] of Object.entries(USER_PROPERTY_DEFAULTS)) {
      expect(metaSchema.properties[key]?.default).toBe(defaultValue);
    }
  });
});
