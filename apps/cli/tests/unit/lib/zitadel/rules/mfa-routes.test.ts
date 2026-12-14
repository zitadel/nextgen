import { getDefaultHumanUserSchemaBody, getDefaultLoginFlow } from "@zitadel/config/defaults";
import type { SetupPreset } from "@zitadel/config/defaults";
import { describe, expect, it } from "vitest";

import { MfaRoutes } from "@/lib/zitadel/rules/mfa-routes";
import { Flow } from "@/lib/zitadel/resources/flows/flow";
import type { JsonObject } from "@/lib/zitadel/types";
import { toJsonObject } from "@/lib/zitadel/utils/json";
import { aConfig, aLoginFlow, anAuthenticationPolicy, aUserSchema } from "@tests/helpers/config";
import { slug } from "@tests/helpers/idp-values";

/**
 * The project a preset scaffolds, with the authentication policy.
 *
 * @param preset - The preset.
 * @param flow - The login flow, the preset's own by default.
 * @param required - What `mfa_enabled` says.
 * @returns The configuration.
 */
function aProject(
  preset: SetupPreset,
  flow = toJsonObject(getDefaultLoginFlow({ preset }), "flow"),
  required = true,
) {
  return aConfig({
    schemas: {
      "human-user.json": toJsonObject(getDefaultHumanUserSchemaBody({ preset }), "schema"),
    },
    flows: { "default-login.json": flow },
    policies: { "authentication.json": anAuthenticationPolicy(required) },
  });
}

/**
 * The start of every warning.
 */
const PREFIX = ".zitadel/flows/default-login.json: with mfa_enabled, a user who finishes through ";

/**
 * The end of every warning.
 */
const SUFFIX = " is refused once the policy is enforced, because no passkey is checked on the way";

describe("MfaRoutes.warnings", () => {
  it.each<[SetupPreset, string]>([
    ["password-passkey", '"skip" on step "passkey" and "skip" on step "register-passkey"'],
    ["passkey-first", '"submit" on step "password" and "submit" on step "register-password"'],
  ])("names the routes of %s that check no passkey", (preset, routes) => {
    const warnings = new MfaRoutes(aProject(preset)).warnings;

    expect(warnings).toEqual([`${PREFIX}${routes}${SUFFIX}`]);
  });

  it("names every provider route of passkey-first with a provider", () => {
    const preset = "passkey-first";
    const flow = Flow.create({
      path: ".zitadel/flows/default-login.json",
      body: toJsonObject(getDefaultLoginFlow({ preset }), "flow"),
    }).withProvider(slug("google"), { password: true, passkey: true }).document;

    const warnings = new MfaRoutes(aProject(preset, flow.body)).warnings;

    expect(warnings).toEqual([
      `${PREFIX}"sso_authenticated" on step "passkey-first", "sso_authenticated" on step "identifier", "submit" on step "password", "sso_authenticated" on step "password", "sso_authenticated" on step "register", "submit" on step "register-password", "submit" on step "register-sso", "submit" on step "sso-conflict", and "sso_authenticated" on step "sso-conflict"${SUFFIX}`,
    ]);
  });

  it("says nothing when the policy does not require MFA", () => {
    const config = aProject("password-passkey", undefined, false);

    const warnings = new MfaRoutes(config).warnings;

    expect(warnings).toEqual([]);
  });

  it("says nothing when there is no authentication policy", () => {
    const config = aConfig({
      flows: {
        "default-login.json": toJsonObject(
          getDefaultLoginFlow({ preset: "password-passkey" }),
          "flow",
        ),
      },
    });

    const warnings = new MfaRoutes(config).warnings;

    expect(warnings).toEqual([]);
  });

  it("says nothing when the skip actions are removed", () => {
    const flow = toJsonObject(getDefaultLoginFlow({ preset: "password-passkey" }), "flow");
    const withoutSkip: JsonObject = JSON.parse(
      JSON.stringify(flow, (key, value) => {
        if (key === "skip") {
          return undefined;
        }
        return value;
      }),
    );

    const warnings = new MfaRoutes(aProject("password-passkey", withoutSkip)).warnings;

    expect(warnings).toEqual([]);
  });

  it("says nothing for a schema that signs nobody in", () => {
    const config = aConfig({
      schemas: {
        "human-user.json": aUserSchema({ "x-auth-methods": { password: { enabled: false } } }),
      },
      flows: { "default-login.json": aLoginFlow() },
      policies: { "authentication.json": anAuthenticationPolicy() },
    });

    const warnings = new MfaRoutes(config).warnings;

    expect(warnings).toEqual([]);
  });

  it("judges a flow whose schema only the server holds", () => {
    const config = aConfig({
      flows: { "default-login.json": aLoginFlow() },
      policies: { "authentication.json": anAuthenticationPolicy() },
    });

    const warnings = new MfaRoutes(config).warnings;

    expect(warnings).toEqual([
      `${PREFIX}"submit" on step "password" and "submit" on step "register-password"${SUFFIX}`,
    ]);
  });

  it.each<[string, JsonObject, string]>([
    ["a purpose alone", { purpose: "login" }, '"submit" on step "register-password"'],
    ["another flow", { action: "switch", target: "done" }, '"submit" on step "register-password"'],
  ])("does not end a route on a transition to %s", (_name, transition, routes) => {
    const preset = "password-first";
    const flow = toJsonObject(getDefaultLoginFlow({ preset }), "flow");
    const rerouted: JsonObject = JSON.parse(
      JSON.stringify(flow, (key, value) => {
        if (key === "password" || value === null || typeof value !== "object") {
          return value;
        }
        if (value.name === "password") {
          return { ...value, transitions: { ...value.transitions, submit: transition } };
        }
        return value;
      }),
    );

    const warnings = new MfaRoutes(aProject(preset, rerouted)).warnings;

    expect(warnings).toEqual([`${PREFIX}${routes}${SUFFIX}`]);
  });

  it("judges a flow whose schema is a pointer to one held elsewhere", () => {
    const config = aConfig({
      schemas: {
        "human-user.json": {
          kind: "schema-url",
          $id: "https://example.com/schemas/human-user.json",
          url: "https://example.com/schemas/human-user.json",
        },
      },
      flows: {
        "default-login.json": aLoginFlow({
          userSchema: "https://example.com/schemas/human-user.json",
        }),
      },
      policies: { "authentication.json": anAuthenticationPolicy() },
    });

    const warnings = new MfaRoutes(config).warnings;

    expect(warnings).toEqual([
      `${PREFIX}"submit" on step "password" and "submit" on step "register-password"${SUFFIX}`,
    ]);
  });

  it.each<[string, string, string]>([
    [
      "an unknown email goes on to create a password",
      "user_not_found",
      '"submit" on step "register-password"',
    ],
    ["a provider account that is not found ends the flow", "sso_user_not_found", ""],
  ])("follows the account when %s", (_name, outcome, route) => {
    const collected = outcome === "user_not_found" ? ["email"] : [];
    const config = aConfig({
      flows: {
        "default-login.json": {
          name: "default-login",
          user_schema: "human-user",
          purposes: { login: "identifier" },
          steps: [
            {
              name: "identifier",
              fields: collected,
              actions: [],
              transitions: {
                [outcome]: { target: outcome === "user_not_found" ? "register-password" : "done" },
              },
            },
            {
              name: "register-password",
              fields: ["x-auth-methods#password"],
              on_success: "create_user",
              actions: [{ name: "submit", kind: "submit" }],
              transitions: { submit: { target: "done" } },
            },
            { name: "done", complete: "show" },
          ],
        },
      },
      policies: { "authentication.json": anAuthenticationPolicy() },
    });

    const warnings = new MfaRoutes(config).warnings;

    expect(config.flows.all).toHaveLength(1);
    expect(warnings).toEqual(route === "" ? [] : [`${PREFIX}${route}${SUFFIX}`]);
  });
});
