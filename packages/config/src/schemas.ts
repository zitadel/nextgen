import {
  BuildReleaseBody,
  PublishApplicationBody,
  PublishBrandingBody,
  PublishFlowDefinitionBody,
  PublishConnectionBody,
  PublishSchemaBody,
  EvaluatePolicyBody,
  PublishPolicyBody,
  publishApplicationBodyApplicationClientsMax,
} from "@zitadel/api/generated/endpoints/zitadelNextGen.zod";
import { distance } from "fastest-levenshtein";
import { z } from "zod";

import defaultPasswordPolicy from "../defaults/default-password-policy.json" with { type: "json" };
import defaultUserCreatePolicy from "../defaults/default-user-create-policy.json" with {
  type: "json",
};
import { isBrandingColor, isBrandingFontFamily, MAX_BRANDING_URL_BYTES } from "./branding-css.js";

const [userSchemaBody, schemaUrlBody] = PublishSchemaBody.options;
const authMethodsBody = userSchemaBody.shape["x-auth-methods"];
const AUTH_METHODS = Object.keys(authMethodsBody.shape);

/** Why `key` is refused under `x-auth-methods`, with the method it is closest to. */
function unknownAuthMethod(key: string): string {
  const [near] = AUTH_METHODS.map((method) => ({ method, cost: distance(key, method) }))
    .filter(({ cost }) => cost <= 2)
    .sort((a, b) => a.cost - b.cost);
  return (
    `${key} is not an authentication method.` +
    (near ? ` Did you mean ${near.method}?` : "") +
    ` Allowed: ${AUTH_METHODS.join(", ")}.`
  );
}

/**
 * `x-auth-methods` as `auth-methods.json` states it, unlike the generated body:
 * strict about its own keys and each method's, and at least one method. The
 * generated Zod drops an unknown key, so a misspelt `pasword` would pass
 * `deploy --dry-run` and the server would refuse the request with a
 * `req.invalid` that names no field. Built from the generated shape, so a
 * method the API adds is allowed here without an edit; the cast keeps the
 * generated types, which strictness does not change.
 */
const strictAuthMethods = z
  .strictObject(
    Object.fromEntries(
      Object.entries(authMethodsBody.shape).map(([name, method]) => [
        name,
        z.strictObject(method.unwrap().shape).optional(),
      ]),
    ) as typeof authMethodsBody.shape,
    {
      error: (issue) =>
        issue.code === "unrecognized_keys"
          ? issue.keys.map(unknownAuthMethod).join(" ")
          : undefined,
    },
  )
  .refine((methods) => Object.keys(methods).length > 0, {
    message: "must list at least one authentication method",
    // Only when every key was a method: a lone `pasword` already has its issue.
    when: ({ issues }) => issues.length === 0,
  });

/**
 * A `.zitadel/schemas/*.json` file: the create body, told apart by `kind` so
 * an issue is reported at its key rather than as no union branch matching,
 * with {@link strictAuthMethods} in place of the generated `x-auth-methods`.
 */
export const schemaConfigSchema = z.discriminatedUnion("kind", [
  userSchemaBody.extend({ "x-auth-methods": strictAuthMethods }),
  schemaUrlBody,
]);

/**
 * A `.zitadel/flows/*.json` body, strict about its top-level keys as the
 * server is: the generated Zod drops an unknown key, so one the server refuses
 * would pass `deploy --dry-run` and fail the deploy.
 */
export const flowConfigSchema = z.strictObject({
  $schema: z.string().optional(),
  ...PublishFlowDefinitionBody.shape.flow_definition.shape,
});
export const createFlowDefinitionRequestSchema = PublishFlowDefinitionBody.extend({
  flow_definition: flowConfigSchema,
});

/**
 * One `.zitadel/connections/<slug>.json` body: the connection document `POST /idps`
 * carries under `idp`. The generated Zod enforces the contract the meta-schema
 * states, including that `client_secret` is a `${{ NAME }}` reference and
 * never a literal. A file is always a project connection, since a team
 * connection is written only through the API, so `oidc.client_secret` stays
 * required here where the API's body lets a team connection leave it out.
 */
const connectionBody = PublishConnectionBody.shape.connection;
const connectionOidc = connectionBody.shape.oidc.unwrap();
export const connectionConfigSchema = connectionBody.extend({
  oidc: connectionOidc
    .extend({
      client_secret: connectionOidc.shape.client_secret
        .unwrap()
        .describe(connectionOidc.shape.client_secret.description ?? ""),
    })
    .optional()
    .describe(connectionBody.shape.oidc.description ?? ""),
});

const applicationBody = PublishApplicationBody.shape.application;
const applicationClientBody = applicationBody.shape.clients.element;

/**
 * One `.zitadel/applications/<slug>.json` body: the application document
 * `POST /applications` carries under `application`. Strict at both levels, as
 * the meta-schema and the server are: the generated Zod drops an unknown key,
 * so a misspelt `redirect_uri` would pass `deploy --dry-run` and fail the
 * deploy. What a release refuses beyond the shape is
 * {@link declaredApplicationIssues}.
 */
export const applicationConfigSchema = z.strictObject({
  $schema: z.string().optional(),
  ...applicationBody.shape,
  clients: z
    .array(z.strictObject(applicationClientBody.shape))
    .min(1)
    .max(publishApplicationBodyApplicationClientsMax),
});

/** One thing a release refuses of an application, at its dot-joined path. */
export type DeclaredApplicationIssue = { path: string; message: string };

/**
 * What a release refuses of an application document that
 * {@link applicationConfigSchema} takes: a client without its `client_id`, and
 * a confidential client that does not name its `secret`. Read from the body as
 * written, so each is reported beside whatever the schema refuses of the same
 * client, rather than only once the client's shape is sound. A client with no
 * `type` is held as confidential, the only type there is.
 */
export function declaredApplicationIssues(document: unknown): DeclaredApplicationIssue[] {
  const clients = (document as { clients?: unknown } | null)?.clients;
  if (!Array.isArray(clients)) {
    return [];
  }
  return clients.flatMap((client: unknown, index): DeclaredApplicationIssue[] => {
    if (typeof client !== "object" || client === null || Array.isArray(client)) {
      return [];
    }
    const { client_id, type, secret } = client as Record<string, unknown>;
    const issues: DeclaredApplicationIssue[] = [];
    if (client_id === undefined) {
      issues.push({
        path: `clients.${index}.client_id`,
        message: "is required: a client declared in a release sets its client_id",
      });
    }
    if ((type === undefined || type === "confidential") && secret === undefined) {
      issues.push({
        path: `clients.${index}.secret`,
        message:
          "is required: a confidential client declared in a release names its secret as a ${{ NAME }} variable",
      });
    }
    return issues;
  });
}

// The generated publish body's branches, in the spec's order.
const [
  authenticationPolicyBody,
  clientAdmitPolicyBody,
  factorEnrollmentPolicyBody,
  passwordSetPolicyBody,
  userCreatePolicyBody,
] = PublishPolicyBody.options;

/** A `.zitadel/policies/authentication.json` file, the authentication policy. */
export const authenticationPolicyFileSchema = z.strictObject({
  $schema: z.string().optional(),
  policy: authenticationPolicyBody.shape.policy,
  config: z.strictObject(authenticationPolicyBody.shape.config.shape),
});

/**
 * A `.zitadel/policies/client_admission.json` file, the client admission
 * policy: which hosts' client ID metadata documents the issuer admits.
 */
export const clientAdmitPolicyFileSchema = z.strictObject({
  $schema: z.string().optional(),
  policy: clientAdmitPolicyBody.shape.policy,
  // The spec's `uniqueItems`, which the generated body does not check.
  config: z
    .strictObject(clientAdmitPolicyBody.shape.config.shape)
    .refine(
      (config) => new Set(config.document_hosts).size === (config.document_hosts?.length ?? 0),
      { path: ["document_hosts"], message: "must not list a host twice" },
    ),
});

/** A `.zitadel/policies/factor_enrollment.json` file, the factor enrollment policy. */
export const factorEnrollmentPolicyFileSchema = z.strictObject({
  $schema: z.string().optional(),
  policy: factorEnrollmentPolicyBody.shape.policy,
  config: z.strictObject(factorEnrollmentPolicyBody.shape.config.shape),
});

/** A `.zitadel/policies/password.json` file, the password policy. */
export const passwordSetPolicyFileSchema = z.strictObject({
  $schema: z.string().optional(),
  policy: passwordSetPolicyBody.shape.policy,
  config: z.strictObject(passwordSetPolicyBody.shape.config.shape),
});

/** A `.zitadel/policies/sign_up.json` file, the sign-up policy. */
export const userCreatePolicyFileSchema = z.strictObject({
  $schema: z.string().optional(),
  policy: userCreatePolicyBody.shape.policy,
  config: z.strictObject(userCreatePolicyBody.shape.config.shape),
});

/**
 * A `.zitadel/policies/<policy>.json` file: the publish body
 * (`POST /policies`) plus `$schema`, one branch per policy. Strict at both
 * levels, unlike the generated body: a typo in a setting must fail
 * `deploy --dry-run`, as the editor's meta-schema (`policy.json`) already
 * flags it. A policy the spec adds is a branch here too, or this stops
 * matching `PublishPolicyBody` and the policy tests fail.
 */
export const policyConfigSchema = z.discriminatedUnion("policy", [
  authenticationPolicyFileSchema,
  clientAdmitPolicyFileSchema,
  factorEnrollmentPolicyFileSchema,
  passwordSetPolicyFileSchema,
  userCreatePolicyFileSchema,
]);

/**
 * The minimum password length NIST SP 800-63B-4 sets for a password that is
 * the only factor. `project create` writes it.
 */
export const RECOMMENDED_PASSWORD_MIN_LENGTH: number = defaultPasswordPolicy.config.min_length;

/**
 * The sign-up protection every project starts with: the server's own guard,
 * a proof of work on every password or passkey sign-up, written down as the
 * `sign_up` policy (ADR 088 §5). `project create` writes it and the platform
 * project deploys it; a server test keeps it equal to the guard, so deleting
 * it loosens nothing.
 */
export const DEFAULT_USER_CREATE_POLICY = userCreatePolicyFileSchema.parse(defaultUserCreatePolicy);

/** The decision a policy test case expects. */
const policyTestExpectSchema = z
  .strictObject({
    allowed: z.boolean(),
    code: z.string().min(1).optional(),
    violations: z.array(z.string().min(1)).optional(),
  })
  // Only a refusal carries a code or violations, so an allowed case that
  // names one could never pass.
  .refine(
    (expect) => !expect.allowed || (expect.code === undefined && expect.violations === undefined),
    "an allowed case names no code or violations",
  );

const [
  clientAdmitEvaluateBody,
  passwordSetEvaluateBody,
  userCreateEvaluateBody,
  authenticationEvaluateBody,
] = EvaluatePolicyBody.options;

/**
 * A `.zitadel/policies/<policy>.test.json` file: cases `zitadel policy
 * test` evaluates (`POST /policies/evaluate`), each with the operation's
 * input, the facts it would look up where it has any, and the decision it
 * expects, one branch per policy. A case of the `authentication` policy has
 * no input: it names its operation. `input` and `facts` come from the
 * generated evaluate body, strict like the policy file, so the editor's
 * `policy-test.json` and this check refuse the same typos.
 */
export const policyTestFileSchema = z.discriminatedUnion("policy", [
  z.strictObject({
    $schema: z.string().optional(),
    policy: clientAdmitEvaluateBody.shape.policy,
    cases: z
      .array(
        z.strictObject({
          name: z.string().min(1),
          input: z.strictObject(clientAdmitEvaluateBody.shape.input.shape),
          expect: policyTestExpectSchema,
        }),
      )
      .min(1),
  }),
  z.strictObject({
    $schema: z.string().optional(),
    policy: passwordSetEvaluateBody.shape.policy,
    cases: z
      .array(
        z.strictObject({
          name: z.string().min(1),
          input: z.strictObject(passwordSetEvaluateBody.shape.input.shape),
          facts: z.strictObject(passwordSetEvaluateBody.shape.facts.unwrap().shape).optional(),
          expect: policyTestExpectSchema,
        }),
      )
      .min(1),
  }),
  z.strictObject({
    $schema: z.string().optional(),
    policy: userCreateEvaluateBody.shape.policy,
    cases: z
      .array(
        z.strictObject({
          name: z.string().min(1),
          input: z.strictObject(userCreateEvaluateBody.shape.input.shape),
          expect: policyTestExpectSchema,
        }),
      )
      .min(1),
  }),
  z.strictObject({
    $schema: z.string().optional(),
    policy: authenticationEvaluateBody.shape.policy,
    cases: z
      .array(
        z.strictObject({
          name: z.string().min(1),
          operation: authenticationEvaluateBody.shape.operation,
          facts: z.strictObject(authenticationEvaluateBody.shape.facts.unwrap().shape).optional(),
          expect: policyTestExpectSchema,
        }),
      )
      .min(1),
  }),
]);

/** The wire shape of a branding revision (`POST /branding` request body). */
export const brandingWireSchema = PublishBrandingBody;

/**
 * `{ "$file": "<path>" }`, which a `.zitadel/` file may hold in place of a
 * string field the OpenAPI YAML marks `x-local: file`. The path is relative to
 * the file holding it; the CLI inlines the content before publishing.
 */
export const localFileReferenceSchema = z.strictObject({ $file: z.string().min(1) });

const BRANDING_THEME = PublishBrandingBody.shape.theme.unwrap();
const BRANDING_PALETTE = BRANDING_THEME.shape.light.unwrap().shape.palette;

/**
 * Run a check only when the checks before it found nothing wrong with the
 * value, so a value is refused once, by the first check that says so.
 *
 * @param payload - What the checks before it found.
 * @returns True when they found nothing.
 */
function whenNothingElseIsWrong(payload: { readonly issues: readonly unknown[] }): boolean {
  return payload.issues.length === 0;
}

/**
 * Hold a URL field to the server's byte limit.
 *
 * @remarks
 * The spec's `maxLength` counts characters while the server counts bytes, so a
 * URL with non-ASCII characters can be short in characters and still too long,
 * and the spec has no way to say bytes. It speaks only for a value the
 * generated checks accepted, so a value is refused once.
 *
 * @param field - The generated URL field.
 * @returns The field, refused at its own path above the limit.
 */
function withinUrlBytes(field: z.ZodOptional<z.ZodString>): z.ZodOptional<z.ZodString> {
  return field
    .unwrap()
    .refine(
      (value) => {
        return new TextEncoder().encode(value).length <= MAX_BRANDING_URL_BYTES;
      },
      {
        message: `must be at most ${MAX_BRANDING_URL_BYTES} bytes`,
        when: whenNothingElseIsWrong,
      },
    )
    .optional();
}

/**
 * One theme side, with its logo held to the server's byte limit and its
 * colours to the colour functions the server allows.
 *
 * @param side - The generated light or dark side.
 * @returns The side.
 */
function brandingThemeSide(
  side: typeof BRANDING_THEME.shape.light,
): typeof BRANDING_THEME.shape.light {
  return side
    .unwrap()
    .extend({
      logo_url: withinUrlBytes(side.unwrap().shape.logo_url),
      palette: withAllowedColours(side.unwrap().shape.palette),
    })
    .optional();
}

/**
 * Hold every palette colour to the colour functions the server allows.
 *
 * @remarks
 * The spec's pattern is deliberately a superset of the server's allowlist: it
 * pins the shape of a value, so it cannot leave its CSS declaration, and the
 * domain decides which functions are colours (`ValidateBrandingColor`; see
 * `branding_pattern_internal_test.go`). A value of the right shape that is not
 * one, such as `var(--brand)`, reaches the server and comes back refused, so
 * `plan` refuses it too. It speaks only for a value the generated checks
 * accepted, so a value is refused once.
 *
 * @param palette - The generated palette of a theme side.
 * @returns The palette, each colour refused at its own path.
 */
function withAllowedColours(palette: typeof BRANDING_PALETTE): typeof BRANDING_PALETTE {
  const shape = palette.unwrap().shape;
  const checked = Object.fromEntries(
    Object.entries(shape).map(([key, colour]) => {
      if (!(colour instanceof z.ZodOptional)) {
        return [key, colour];
      }
      return [
        key,
        colour
          .unwrap()
          .refine(isBrandingColor, {
            message:
              "must be hex (#4F46E5), a CSS colour name, or one of the colour functions rgb(), rgba(), hsl(), hsla(), hwb(), lab(), lch(), oklab(), oklch(), color() or color-mix()",
            when: whenNothingElseIsWrong,
          })
          .optional(),
      ];
    }),
  ) as typeof shape;
  return palette.unwrap().extend(checked).optional();
}

/**
 * The local `.zitadel/branding/*.json` dialect: the wire shape, where
 * `liquid_template` may also be a `$file` reference to the sibling `.liquid`
 * template (the meta-schema `branding.json` mirrors this).
 *
 * @remarks
 * The values the server gates are held to the spec's own patterns, which carry
 * their messages (`x-zitadel-pattern-message`), so a refusal names its field
 * and says what a valid value looks like. What the spec cannot say is checked
 * at the field it is about: a URL's byte limit, the
 * colour functions the server allows, and the pair of a stylesheet and its
 * font stack, which the server rejects as a pair (validateBrandingFontURL), or
 * apply fails after schemas and flows have already been written.
 */
export const brandingConfigSchema = z.strictObject({
  // Strict, unlike the generated wire schema: a typo like `hero_urll`
  // must fail plan, not silently pass and get ignored by the server. The
  // editor meta-schema already rejects unknown keys; the CLI gate has to
  // agree.
  ...PublishBrandingBody.shape,
  logo_url: withinUrlBytes(PublishBrandingBody.shape.logo_url),
  hero_url: withinUrlBytes(PublishBrandingBody.shape.hero_url),
  theme: BRANDING_THEME.extend({
    light: brandingThemeSide(BRANDING_THEME.shape.light),
    dark: brandingThemeSide(BRANDING_THEME.shape.dark),
  }).optional(),
  typography: PublishBrandingBody.shape.typography
    .unwrap()
    .safeExtend({
      // The spec's pattern allows a comma inside a quoted name, but the server
      // splits the stack on every comma (ValidateBrandingFontFamily), so
      // `"Acme, Inc", sans-serif` reaches it and comes back refused.
      font_family: PublishBrandingBody.shape.typography
        .unwrap()
        .shape.font_family.unwrap()
        .refine(isBrandingFontFamily, {
          message:
            'must be comma-separated font names, each an identifier (Inter, ui-sans-serif) or a quoted name ("APK Futural") with no comma inside the quotes',
          when: whenNothingElseIsWrong,
        })
        .optional(),
      font_url: withinUrlBytes(PublishBrandingBody.shape.typography.unwrap().shape.font_url),
    })
    .optional(),
  $schema: z.string().optional(),
  liquid_template: z
    .union([PublishBrandingBody.shape.liquid_template.unwrap(), localFileReferenceSchema])
    .optional(),
});

/**
 * The local `.zitadel/oauth/oauth.json` dialect: the bundle's `oauth` shape
 * (the meta-schema `oauth-settings.json` mirrors this), strict so a misspelt
 * key fails the dry run instead of being dropped by the server.
 */
export const oauthConfigSchema = z.strictObject({
  $schema: z.string().optional(),
  ...BuildReleaseBody.shape.bundle.shape.oauth.unwrap().shape,
});
