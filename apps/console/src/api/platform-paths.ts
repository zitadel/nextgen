/**
 * The platform has its own paths under `/api/v1/platform`: it is none of the
 * projects, so no call names its project. Inside the server it is still a
 * project (the platform project), and the console's screens are a project's,
 * drawn for it at the root (D42). So a call that names the platform project
 * goes to the platform's operation (`createUser` → `createPlatformUser`,
 * `getProject` → `getPlatform`), which takes no project.
 */

/**
 * The platform's operation for a project operation: the verb stays first and
 * `Platform` follows it, or follows `My` (`getMyUser` → `getMyPlatformUser`),
 * standing in for `Project` (`getProject` → `getPlatform`,
 * `addProjectOrigin` → `addPlatformOrigin`), as the server's generator names
 * it (api/cmd/gen_platform_paths).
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
  let rest = operation.slice(at);
  if (/^Project(?:[A-Z]|$)/.test(rest)) {
    rest = rest.slice("Project".length);
  }
  return `${operation.slice(0, at)}Platform${rest}`;
}

/**
 * `api`, with every project operation that has a platform twin sending a call
 * for the platform project (its first argument) to the twin instead.
 *
 * @param api - The bound API client.
 * @param platformProjectId - The platform project's id, read at call time;
 *   `undefined` when the console signs in to an ordinary project.
 */
export function withPlatformPaths<T extends object>(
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
