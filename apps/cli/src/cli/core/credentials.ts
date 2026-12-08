import type { EnvironmentKey } from "@/lib/environment";

import { type Refusal, refusalError } from "./refusal";

/**
 * The credentials a command can authenticate with, and the variable each one
 * is read from. A command declares which one it needs (`static credential` on
 * {@link import("./environment-command").EnvironmentCommand}); the other is
 * never tried in its place, because a token that works but carries the wrong
 * reach is worse than a command that stops and names the variable it wants.
 */
export const CREDENTIALS = {
  project: "ZITADEL_PROJECT_SECRET",
  preview: "ZITADEL_PUBLISHABLE_KEY",
} as const satisfies Record<string, EnvironmentKey>;

export type CredentialKind = keyof typeof CREDENTIALS;

/**
 * The id of the platform's own project. It is the platform, not a project a
 * command acts on: its accounts are the platform commands, such as
 * `zitadel platform user list`, and nothing else in
 * it is a project command's to change.
 */
const PLATFORM_PROJECT_ID = "proj_platform";

/** How `--project` or `zitadel project use` is refused the platform's own project. */
const PLATFORM_IS_NO_PROJECT_REFUSAL = {
  code: "E_VALIDATION",
  message: "{project} is the platform, not a project",
  hint: "The platform's own accounts are listed with `zitadel platform user list`, `zitadel platform team list` and `zitadel platform session list`. Name one of your projects instead; `zitadel project list` lists them.",
  next: [{ id: "project:list" }],
} as const satisfies Refusal;

/**
 * The project a project secret is for, as its prefix names it:
 * `zsk_<project>.<jwe>`, or the older `zsk_<cell>_<project>.<jwe>`.
 *
 * @param secret - The secret.
 * @returns The project's id, or undefined when the secret names none.
 */
export function projectOfSecret(secret: string): string | undefined {
  const named = /^zsk_(?:[a-z0-9]{1,16}_)?(proj_[A-Za-z0-9_-]{1,64})\.[^.]/.exec(secret);
  return named?.[1];
}

/**
 * Refuses the platform's own project where a command was asked to act on a
 * project: it is the platform, which the platform commands act on.
 *
 * @param projectId - The project named, if one was.
 * @throws {ZitadelError} `E_VALIDATION` when it is the platform's own project.
 */
export function refusePlatformProject(projectId: string | undefined): void {
  if (projectId === PLATFORM_PROJECT_ID) {
    throw refusalError(PLATFORM_IS_NO_PROJECT_REFUSAL, { project: projectId });
  }
}
