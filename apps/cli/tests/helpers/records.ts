import type { GetConfiguration200, GetVariable200 } from "@zitadel/api/generated/model";

import type { Answer } from "@tests/helpers/api-answers";

/**
 * The project every record and service in the tests belongs to.
 */
export const PROJECT_ID = "proj_1";

/**
 * The primary origin that the mock project helpers register.
 */
export const PRIMARY_ORIGIN = "https://app.acme.com";

/**
 * The preview pattern the preview fixtures register.
 */
export const PREVIEW_PATTERN = "https://*-acme.vercel.app";

/**
 * What a project serves, as the configuration read answers it: revision
 * `sha256:1`, applied from no commit, serving no resources.
 *
 * @param overrides - Fields to set in place of the defaults.
 * @returns The served configuration.
 */
export function aLiveConfiguration(
  overrides: Answer<GetConfiguration200> = {},
): Answer<GetConfiguration200> {
  return {
    revision: "sha256:1",
    applied_at: "2026-01-01T00:00:00Z",
    message: null,
    git_sha: null,
    git_dirty: false,
    resources: [],
    ...overrides,
  };
}

/**
 * A variable's value as the API answers it: a plain value, or `{ secret: true }`.
 */
export type HeldVariable = GetVariable200["primary"];

/**
 * A value the API answers for a secret variable: named, never disclosed.
 */
export const SECRET_VARIABLE: HeldVariable = { secret: true };
