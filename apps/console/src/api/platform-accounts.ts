/**
 * The platform's own accounts (its users, teams and sessions) have their own
 * paths under `/api/v1/platform`: adding a person to the platform makes a
 * Zitadel account, which is not adding an end user to a project. The
 * console's screens manage any project's users and teams, the platform's
 * among them, so a call that names the platform project goes to the
 * platform's operation (`createUser` → `createPlatformUser`), which takes no
 * project.
 */

/**
 * The platform's operation for a project operation: the verb stays first and
 * `Platform` follows it, or follows `My` (`getMyUser` → `getMyPlatformUser`),
 * as the server's generator names it (api/cmd/gen_platform_paths).
 */
export function platformOperationName(operation: string): string {
  const match = /[A-Z]/.exec(operation);
  if (!match) {
    return `${operation}Platform`;
  }
  let at = match.index;
  if (operation.startsWith("My", at)) {
    at += "My".length;
  }
  return `${operation.slice(0, at)}Platform${operation.slice(at)}`;
}

/**
 * `api`, with every project operation that has a platform twin sending a call
 * for the platform project (its first argument) to the twin instead.
 *
 * @param api - The bound API client.
 * @param platformProjectId - The platform project's id, read at call time;
 *   `undefined` when the console signs in to an ordinary project.
 */
export function withPlatformAccounts<T extends object>(
  api: T,
  platformProjectId: () => string | undefined,
): T {
  type Operation = ((...args: unknown[]) => unknown) & Record<string, unknown>;
  // A call for the platform project goes to the twin. An operation's own
  // helpers (a list's `.all`) take the project first too, and are routed the
  // same way.
  const route = (name: string, project: Operation, platform: Operation): Operation => {
    const wrapper = ((...args: unknown[]) => {
      const id = platformProjectId();
      return id && args[0] === id ? platform(...args.slice(1)) : project(...args);
    }) as Operation;
    Object.defineProperty(wrapper, "name", { value: name });
    for (const [key, helper] of Object.entries(project)) {
      const twin = platform[key];
      wrapper[key] =
        typeof helper === "function" && typeof twin === "function"
          ? route(key, helper as Operation, twin as Operation)
          : helper;
    }
    return wrapper;
  };
  const operations = api as Record<string, unknown>;
  const routed: Record<string, unknown> = {};
  for (const [name, value] of Object.entries(operations)) {
    const twin = operations[platformOperationName(name)];
    routed[name] =
      typeof value === "function" && typeof twin === "function"
        ? route(name, value as Operation, twin as Operation)
        : value;
  }
  return Object.freeze(routed) as T;
}
