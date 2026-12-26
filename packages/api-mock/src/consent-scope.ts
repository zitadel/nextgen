import type { CreateSignIn200ActionsItemScopesItem } from "@zitadel/api/generated/model";

/**
 * A scope of the action `consent`, as the server classifies it
 * (`internal/domain/consent_scope.go`): the `.read` suffix reads, the
 * `.delete` suffix deletes, `offline_access` keeps the client connected, and
 * any other verb changes. Reading and staying connected start ticked.
 */
export function consentScopeItem(name: string): CreateSignIn200ActionsItemScopesItem {
  const access =
    name === "offline_access"
      ? "offline"
      : name.endsWith(".read")
        ? "read"
        : name.endsWith(".delete")
          ? "delete"
          : "change";
  const dot = name.indexOf(".");
  return {
    name,
    ...(access !== "offline" && dot > 0 ? { group: name.slice(0, dot) } : {}),
    access,
    selected: access === "read" || access === "offline",
  };
}

/**
 * Whether the server takes an accept with these scopes: a list of
 * requested scope names that, when the request asks for any API scope,
 * holds one. An accept that names none is refused when the request asks for
 * an API scope, since the person chooses those; for a request without one it
 * grants what starts ticked.
 */
export function consentGrantAccepted(
  requested: readonly string[],
  chosen: readonly string[] | undefined,
): boolean {
  const api = (names: readonly string[]) => names.filter((name) => name !== "offline_access");
  if (chosen === undefined) return api(requested).length === 0;
  if (!chosen.every((name) => requested.includes(name))) return false;
  return api(requested).length === 0 || api(chosen).length > 0;
}
