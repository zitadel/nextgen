import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";

import { PublishError } from "@/lib/publish/errors";
import { validateStep } from "@/lib/publish/steps/validate";
import {
  aBranding,
  aConfig,
  anOidcConnection,
  aPasswordPolicy,
  aStore,
  aUserSchema,
  PASSWORD_POLICY,
} from "@tests/helpers/config";
import { answeringVariables } from "@tests/helpers/api-answers";
import { SECRET_VARIABLE } from "@tests/helpers/records";
import { aSchemaListing } from "@tests/helpers/schemas";
import { aStepContext } from "@tests/helpers/step-context";
import { rejectionOf } from "@tests/helpers/thrown-value";

/**
 * What the step reports for a configuration it accepts.
 */
const ACCEPTED = { warnings: [] };

/**
 * A connection whose client secret is written out rather than referenced.
 */
const LITERAL_SECRET = anOidcConnection({ oidc: { client_secret: "a-literal-secret" } });

/**
 * The project's variables, holding the secret the default connection names.
 */
const ACME_SECRET_HELD = { ACME_CLIENT_SECRET: SECRET_VARIABLE };

describe("validateStep", () => {
  it("passes when every referenced variable resolves and every kind is valid", async () => {
    const config = aConfig({
      schemas: { "human-user.json": aUserSchema({ $comment: "${PRESENT_VAR}" }) },
      branding: { "branding.json": aBranding() },
    });

    const result = await validateStep.run(aStepContext({ config, env: { PRESENT_VAR: "v1" } }));

    expect(result).toEqual(ACCEPTED);
  });

  it("refuses a resource naming an environment variable the env lacks", async () => {
    const config = aConfig({
      schemas: { "human-user.json": aUserSchema({ $comment: "${MISSING_VAR}" }) },
    });

    const error = await rejectionOf(() => {
      return validateStep.run(aStepContext({ config }));
    });

    expect(error).toBeInstanceOf(PublishError);
    expect(error).toMatchObject({
      code: "E_VALIDATION",
      message: expect.stringContaining("MISSING_VAR"),
    });
  });

  it("names every refused file in one refusal", async () => {
    const config = aConfig({
      schemas: { "a.json": { objectType: "a" }, "b.json": { objectType: "b" } },
    });

    const error = await rejectionOf(() => {
      return validateStep.run(aStepContext({ config }));
    });

    expect(error).toBeInstanceOf(PublishError);
    expect(error).toMatchObject({
      message: expect.stringMatching(
        /\.zitadel\/schemas\/a\.json[\s\S]*\.zitadel\/schemas\/b\.json/,
      ),
    });
  });

  it("counts a single refused file as one issue", async () => {
    const config = aConfig({ schemas: { "a.json": { objectType: "a" } } });

    const error = await rejectionOf(() => {
      return validateStep.run(aStepContext({ config }));
    });

    expect(error).toMatchObject({
      message: expect.stringMatching(/^Configuration validation failed \(1 issue\):/),
    });
  });

  it("counts several refused files as issues", async () => {
    const config = aConfig({
      schemas: { "a.json": { objectType: "a" }, "b.json": { objectType: "b" } },
    });

    const error = await rejectionOf(() => {
      return validateStep.run(aStepContext({ config }));
    });

    expect(error).toMatchObject({
      message: expect.stringMatching(/^Configuration validation failed \(\d+ issues\):/),
    });
  });

  describe("with a schema file", () => {
    it("refuses one that is not a user schema", async () => {
      const config = aConfig({ schemas: { "human-user.json": { objectType: "human-user" } } });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(error).toMatchObject({ code: "E_VALIDATION" });
    });

    it("refuses an x-auth-methods key that is no authentication method, naming the file", async () => {
      const schema = aUserSchema({
        "x-auth-methods": { password: { enabled: true }, pasword: { enabled: true } },
      });
      const config = aConfig({ schemas: { "human-user.json": schema } });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(error).toMatchObject({
        details: {
          issues: [
            expect.objectContaining({
              path: ".zitadel/schemas/human-user.json",
              message: expect.stringMatching(/x-auth-methods pasword is not/),
            }),
          ],
        },
      });
    });
  });

  describe("with a schema holding a key its meta-schema refuses", () => {
    const config = aConfig({
      schemas: {
        "human-user.json": aUserSchema({
          properties: { firstName: { type: "string", minimumLength: 3 } },
        }),
      },
    });

    it("names the key and its path", async () => {
      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toMatchObject({
        details: {
          issues: [
            expect.objectContaining({
              path: ".zitadel/schemas/human-user.json",
              message:
                "properties.firstName minimumLength is not an allowed key. Did you mean minLength?",
            }),
          ],
        },
      });
    });

    it("says a key a newer server added needs a CLI as new as the server", async () => {
      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toMatchObject({
        reason: "publish-validation-failed-newer-key",
      });
    });
  });

  describe("with a connection file", () => {
    it("refuses a literal client_secret, naming the file", async () => {
      const config = aConfig({ connections: { "acme.json": LITERAL_SECRET } });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(error).toMatchObject({
        code: "E_VALIDATION",
        message: expect.stringContaining(
          ".zitadel/connections/acme.json: client_secret must reference a variable, not hold a value",
        ),
      });
    });

    it("tells a literal client_secret how to publish it", async () => {
      const config = aConfig({ connections: { "acme.json": LITERAL_SECRET } });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(error).toMatchObject({
        reason: "publish-literal-secret",
      });
    });

    it("states both a literal client_secret and a key a newer server may have added", async () => {
      const config = aConfig({
        connections: { "acme.json": LITERAL_SECRET },
        schemas: {
          "human-user.json": aUserSchema({
            properties: { firstName: { type: "string", minimumLength: 3 } },
          }),
        },
      });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(error).toMatchObject({
        reason: "publish-literal-secret-newer-key",
      });
    });

    it("words the hint of a refusal without claiming the server enforces every rule", async () => {
      const config = aConfig({ schemas: { "user.json": { objectType: "user" } } });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toMatchObject({
        reason: "publish-validation-failed",
      });
    });

    it("leaves out the subject-claim advice when the connections could not be listed", async ({
      server,
    }) => {
      answeringVariables(server, ACME_SECRET_HELD);
      const config = aConfig({
        schemas: { "staff.json": aSchemaListing(["acme"]) },
        connections: {
          "acme.json": anOidcConnection({
            subject_claim: "email",
            claim_mapping: { email: "email" },
            oidc: { scopes: ["openid", "email"] },
          }),
        },
      });

      const unlisted = await validateStep.run(aStepContext({ config, deployedUnknown: true }));
      const listed = await validateStep.run(aStepContext({ config }));

      expect(unlisted).toEqual(ACCEPTED);
      expect(listed?.warnings).toContainEqual(expect.stringContaining("subject_claim is"));
    });

    it.each([
      ["on a dry run", { dryRun: true }],
      ["for a preview", { mode: "preview" }],
    ] as const)("refuses a literal client_secret %s too", async (_run, overrides) => {
      const config = aConfig({ connections: { "acme.json": LITERAL_SECRET } });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config, ...overrides }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(error).toMatchObject({ code: "E_VALIDATION" });
    });

    it("refuses a literal client_secret in a later one after an earlier one passes", async ({
      server,
    }) => {
      answeringVariables(server, ACME_SECRET_HELD);
      const config = aConfig({
        connections: { "a-acme.json": anOidcConnection(), "b-acme.json": LITERAL_SECRET },
      });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(error).toMatchObject({
        code: "E_VALIDATION",
        message: expect.stringContaining(
          ".zitadel/connections/b-acme.json: client_secret must reference",
        ),
      });
    });

    it("refuses a literal client_secret before the project's variables are read", async ({
      server,
    }) => {
      const read = answeringVariables(server, {});
      const config = aConfig({ connections: { "acme.json": LITERAL_SECRET } });

      await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(read).toEqual([]);
    });

    it("never echoes a literal client_secret in the refusal", async () => {
      const config = aConfig({ connections: { "acme.json": LITERAL_SECRET } });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(JSON.stringify(error)).not.toContain("a-literal-secret");
    });

    it("refuses an oidc block naming some endpoints but not the rest", async () => {
      const partial = anOidcConnection({
        oidc: { authorization_endpoint: "https://sso.acme.example/auth" },
      });
      const config = aConfig({ connections: { "acme.json": partial } });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(error).toMatchObject({
        message: expect.stringContaining(
          ".zitadel/connections/acme.json: oidc names some endpoints but not jwks_uri, token_endpoint, userinfo_endpoint",
        ),
      });
    });

    it("passes an oidc block naming every endpoint", async ({ server }) => {
      answeringVariables(server, ACME_SECRET_HELD);
      const complete = anOidcConnection({
        claim_mapping: { email: "email" },
        oidc: {
          scopes: ["openid", "email"],
          authorization_endpoint: "https://sso.acme.example/auth",
          jwks_uri: "https://sso.acme.example/jwks",
          token_endpoint: "https://sso.acme.example/token",
          userinfo_endpoint: "https://sso.acme.example/userinfo",
        },
      });
      const config = aConfig({
        schemas: { "staff.json": aSchemaListing(["acme"]) },
        connections: { "acme.json": complete },
      });

      const result = await validateStep.run(aStepContext({ config }));

      expect(result).toEqual(ACCEPTED);
    });

    it("refuses a later malformed one, naming that file", async ({ server }) => {
      answeringVariables(server, ACME_SECRET_HELD);
      const config = aConfig({
        connections: {
          "a-acme.json": anOidcConnection(),
          "b-bad.json": { slug: "bad", protocol: "oidc" },
        },
      });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(error).toMatchObject({
        code: "E_VALIDATION",
        message: expect.stringContaining(".zitadel/connections/b-bad.json"),
      });
    });

    it("refuses one naming a variable the project lacks", async ({ server }) => {
      answeringVariables(server, {});
      const config = aConfig({ connections: { "acme.json": anOidcConnection() } });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(error).toMatchObject({ code: "E_CREDENTIAL_MISSING" });
    });
  });

  describe("with a policy file", () => {
    it("passes one that is valid and named after its operation", async () => {
      const config = aConfig({ policies: { [`${PASSWORD_POLICY}.json`]: aPasswordPolicy() } });

      const result = await validateStep.run(aStepContext({ config }));

      expect(result).toEqual(ACCEPTED);
    });

    it("refuses an unknown setting or a value outside its bounds, naming the file", async () => {
      const policy = aPasswordPolicy({ min_length: 0, colour: 1 });
      const config = aConfig({ policies: { [`${PASSWORD_POLICY}.json`]: policy } });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(error).toMatchObject({
        code: "E_VALIDATION",
        message: expect.stringContaining(`.zitadel/policies/${PASSWORD_POLICY}.json: config`),
      });
    });

    it("refuses one not named after its operation", async () => {
      const config = aConfig({ policies: { "passwords.json": aPasswordPolicy() } });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(error).toMatchObject({
        code: "E_VALIDATION",
        message: expect.stringContaining(
          `.zitadel/policies/passwords.json: holds the ${PASSWORD_POLICY} policy, so it must be named ${PASSWORD_POLICY}.json`,
        ),
      });
    });
  });

  describe("with a branding descriptor", () => {
    it.each([
      ["a malformed logo_url", aBranding({ logo_url: "not-a-url" }), "logo_url"],
      [
        "the retired liquid_template_file key",
        { layout: "centered", liquid_template_file: "./login.liquid" },
        '"liquid_template": { "$file": "./login.liquid" }',
      ],
      [
        "a template that leaves out the mandatory gates",
        aBranding({ liquid_template: "<zl-page-shell></zl-page-shell>" }),
        "mandatory-gates",
      ],
      [
        "a template carrying a script tag",
        aBranding({ liquid_template: "<script>alert(1)</script>{% mandatory_gates %}" }),
        "no-script-tag",
      ],
      [
        "a $file reference that cannot be read",
        aBranding({ liquid_template: { $file: "./missing.liquid" } }),
        "missing.liquid",
      ],
    ])("refuses %s, saying why", async (_problem, branding, why) => {
      const config = aConfig({ branding: { "branding.json": branding } });

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(error).toMatchObject({ code: "E_VALIDATION", message: expect.stringContaining(why) });
    });

    it("passes with a template read through a $file reference", async () => {
      const config = aConfig({
        branding: { "branding.json": aBranding({ liquid_template: { $file: "./login.liquid" } }) },
      });
      const store = aStore({}, { ".zitadel/branding/login.liquid": "{% mandatory_gates %}" });

      const result = await validateStep.run(aStepContext({ config, store }));

      expect(result).toEqual(ACCEPTED);
    });

    it("refuses a $file template referencing a variable the env lacks", async () => {
      const config = aConfig({
        branding: { "branding.json": aBranding({ liquid_template: { $file: "./login.liquid" } }) },
      });
      const store = aStore(
        {},
        { ".zitadel/branding/login.liquid": "<p>${BRAND_NAME}</p>{% mandatory_gates %}" },
      );

      const error = await rejectionOf(() => {
        return validateStep.run(aStepContext({ config, store }));
      });

      expect(error).toBeInstanceOf(PublishError);
      expect(error).toMatchObject({
        code: "E_VALIDATION",
        message: expect.stringContaining("BRAND_NAME"),
      });
    });
  });
});
