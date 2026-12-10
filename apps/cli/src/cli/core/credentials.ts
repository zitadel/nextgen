import type { EnvironmentKey } from "@/lib/environment";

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
 * The project a person signed in with `zitadel login` acts on when nothing
 * names one: their home project, the platform project their account lives in
 * (`domain.PlatformProjectID` on the server). The server signs people in to
 * the platform with OAuth only where the platform project has this id.
 */
export const HOME_PROJECT_ID = "proj_platform";
