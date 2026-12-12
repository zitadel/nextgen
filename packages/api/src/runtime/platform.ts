/**
 * The project the platform is inside the server: the people who use Zitadel,
 * their teams and sessions, and the console's sign-in. The API addresses it at
 * `/platform`, never as a project, and the client has no functions of its own
 * for it: call a project operation with `PLATFORM_PROJECT_ID`, and the request
 * goes to the platform's path (`queryUsers(client, PLATFORM_PROJECT_ID, …)` is
 * `POST /api/v1/platform/users/query`).
 */
export const PLATFORM_PROJECT_ID = "proj_platform";

const PLATFORM_PROJECT_PATH = `/projects/${PLATFORM_PROJECT_ID}`;

/**
 * `path`, an operation's path below the API prefix, on the platform's own
 * path when it names the platform project's; any other path as it is.
 */
export function platformPath(path: string): string {
  if (
    path !== PLATFORM_PROJECT_PATH &&
    !path.startsWith(`${PLATFORM_PROJECT_PATH}/`) &&
    !path.startsWith(`${PLATFORM_PROJECT_PATH}?`)
  ) {
    return path;
  }
  return `/platform${path.slice(PLATFORM_PROJECT_PATH.length)}`;
}
