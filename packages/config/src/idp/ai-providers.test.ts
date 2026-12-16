import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import Ajv2020 from "ajv/dist/2020";
import { describe, expect, it } from "vitest";

import { ChatGptProvider } from "./chatgpt.js";
import { ClaudeProvider } from "./claude.js";

const packageRoot = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const validateConnection = new Ajv2020({ strict: false, validateFormats: false }).compile(
  JSON.parse(readFileSync(join(packageRoot, "meta-schemas/idp-connection.json"), "utf8")) as object,
);

const PROFILE_SCHEMA_PROPERTIES = ["email", "givenName", "familyName"];
const oidcOf = (document: Record<string, unknown>) => document.oidc as Record<string, unknown>;

describe("the Claude connection", () => {
  const connection = () =>
    new ClaudeProvider().connection({ schemaProperties: PROFILE_SCHEMA_PROPERTIES });

  it("passes idp-connection.json", () => {
    expect(validateConnection(connection())).toBe(true);
  });

  it("reads claims from the ID token and sends the secret in the body", () => {
    // Claude publishes no userinfo endpoint, and its token endpoint ignores an
    // HTTP Basic header: either default would fail every sign-in.
    expect(oidcOf(connection())).toMatchObject({
      issuer: "https://identity.anthropic.com/users",
      id_token_mapping: true,
      token_endpoint_auth_method: "client_secret_post",
      scopes: ["openid", "email", "profile"],
      client_id: "${{ CLAUDE_CLIENT_ID }}",
      client_secret: "${{ CLAUDE_CLIENT_SECRET }}",
    });
  });

  it("maps only email, since Claude has no given or family name", () => {
    expect(connection().claim_mapping).toEqual({ email: "email" });
    expect(connection().verified_claims).toEqual({ email: "email_verified" });
    expect(connection().template).toBe("claude");
  });

  it("keeps the protocol settings when the issuer points at a stand-in", () => {
    const document = new ClaudeProvider().connection({
      schemaProperties: ["email"],
      endpoints: { issuer: "http://127.0.0.1:9999" as never },
    });
    expect(oidcOf(document)).toMatchObject({
      issuer: "http://127.0.0.1:9999",
      id_token_mapping: true,
    });
  });
});

describe("the ChatGPT connection", () => {
  const connection = () =>
    new ChatGptProvider().connection({ schemaProperties: PROFILE_SCHEMA_PROPERTIES });

  it("passes idp-connection.json", () => {
    expect(validateConnection(connection())).toBe(true);
  });

  it("uses the engine's defaults: userinfo and HTTP Basic, which OpenAI serves", () => {
    const oidc = oidcOf(connection());
    expect(oidc.issuer).toBe("https://auth.openai.com");
    expect(oidc).not.toHaveProperty("id_token_mapping");
    expect(oidc).not.toHaveProperty("token_endpoint_auth_method");
    expect(connection().claim_mapping).toEqual({
      email: "email",
      givenName: "given_name",
      familyName: "family_name",
    });
    expect(connection().template).toBe("chatgpt");
  });
});
