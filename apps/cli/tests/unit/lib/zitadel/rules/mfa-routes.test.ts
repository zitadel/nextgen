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

/**
 * The route a sign-up with a password ends on.
 */
const SIGN_UP_ROUTE = '"submit" on step "register-password"';

/**
 * Both routes a password alone ends on.
 */
const PASSWORD_ROUTES = `"submit" on step "password" and ${SIGN_UP_ROUTE}`;

/**
 * The reference of a schema held elsewhere.
 */
const POINTER = "https://example.com/schemas/human-user.json";

/**
 * One step of a preset's login flow.
 */
type PresetStep = ReturnType<typeof getDefaultLoginFlow>["steps"][number];

/**
 * A preset's login flow with each step edited.
 *
 * @param preset - The preset.
 * @param edit - What to make of a step.
 * @returns The flow document.
 */
function anEditedFlow(preset: SetupPreset, edit: (step: PresetStep) => PresetStep): JsonObject {
  const flow = getDefaultLoginFlow({ preset });
  return toJsonObject({ ...flow, steps: flow.steps.map(edit) }, "flow");
}

/**
 * A step without its "skip" action and transition.
 *
 * @param step - The step.
 * @returns The step without them.
 */
function withoutSkip(step: PresetStep): PresetStep {
  if (step.transitions === undefined) {
    return step;
  }
  return {
    ...step,
    actions: step.actions?.filter((action) => {
      return action.name !== "skip";
    }),
    transitions: Object.fromEntries(
      Object.entries(step.transitions).filter(([outcome]) => {
        return outcome !== "skip";
      }),
    ),
  };
}

describe("MfaRoutes.warnings", () => {
  it.each<[SetupPreset, string]>([
    ["password-passkey", '"skip" on step "passkey" and "skip" on step "register-passkey"'],
    ["passkey-first", PASSWORD_ROUTES],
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

  it.each<[string, ReturnType<typeof aConfig>]>([
    ["the policy does not require MFA", aProject("password-passkey", undefined, false)],
    [
      "there is no authentication policy",
      aConfig({ flows: { "default-login.json": aLoginFlow() } }),
    ],
    [
      "the skip actions are removed",
      aProject("password-passkey", anEditedFlow("password-passkey", withoutSkip)),
    ],
    [
      "the schema signs nobody in",
      aConfig({
        schemas: {
          "human-user.json": aUserSchema({ "x-auth-methods": { password: { enabled: false } } }),
        },
        flows: { "default-login.json": aLoginFlow() },
        policies: { "authentication.json": anAuthenticationPolicy() },
      }),
    ],
    [
      "a new purpose drops the user before the flow ends",
      aConfig({
        flows: {
          "default-login.json": {
            name: "default-login",
            user_schema: "human-user",
            purposes: { login: "identifier" },
            steps: [
              {
                name: "identifier",
                fields: ["email"],
                actions: [
                  { name: "submit", kind: "submit" },
                  { name: "help", kind: "navigate" },
                ],
                transitions: { submit: { target: "again" }, help: { target: "done" } },
              },
              {
                name: "again",
                actions: [{ name: "submit", kind: "submit" }],
                transitions: { submit: { purpose: "login" } },
              },
              { name: "done", complete: "show" },
            ],
          },
        },
        policies: { "authentication.json": anAuthenticationPolicy() },
      }),
    ],
  ])("says nothing when %s", (_name, config) => {
    const warnings = new MfaRoutes(config).warnings;

    expect(config.flows.all).toHaveLength(1);
    expect(warnings).toEqual([]);
  });

  it("judges a flow whose schema only the server holds", () => {
    const config = aConfig({
      flows: { "default-login.json": aLoginFlow() },
      policies: { "authentication.json": anAuthenticationPolicy() },
    });

    const warnings = new MfaRoutes(config).warnings;

    expect(warnings).toEqual([`${PREFIX}${PASSWORD_ROUTES}${SUFFIX}`]);
  });

  it.each<[string, NonNullable<PresetStep["transitions"]>[string]]>([
    ["a purpose alone", { purpose: "login" }],
    ["another flow", { action: "switch", target: "done" }],
  ])("does not end a route on a transition to %s", (_name, transition) => {
    const preset = "password-first";
    const rerouted = anEditedFlow(preset, (step) => {
      if (step.name !== "password") {
        return step;
      }
      return { ...step, transitions: { ...step.transitions, submit: transition } };
    });

    const warnings = new MfaRoutes(aProject(preset, rerouted)).warnings;

    expect(warnings).toEqual([`${PREFIX}${SIGN_UP_ROUTE}${SUFFIX}`]);
  });

  it("judges a flow whose schema is a pointer to one held elsewhere", () => {
    const config = aConfig({
      schemas: {
        "human-user.json": {
          kind: "schema-url",
          $id: POINTER,
          url: POINTER,
        },
      },
      flows: {
        "default-login.json": aLoginFlow({ userSchema: POINTER }),
      },
      policies: { "authentication.json": anAuthenticationPolicy() },
    });

    const warnings = new MfaRoutes(config).warnings;

    expect(warnings).toEqual([`${PREFIX}${PASSWORD_ROUTES}${SUFFIX}`]);
  });

  it.each<[string, string, string]>([
    ["an unknown email goes on to create a password", "user_not_found", SIGN_UP_ROUTE],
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
