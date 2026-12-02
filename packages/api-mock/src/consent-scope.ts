import type { CreateFlow201StepConsentScopesItem } from "@zitadel/api/generated/model";

/**
 * The consent step's scopes, as the engine classifies them
 * (`internal/domain/consent_scope.go`): the `.read` suffix reads, the
 * `.delete` suffix deletes, `offline_access` keeps the client connected, and
 * any other verb changes. Reading and staying connected start ticked.
 */
export function consentScopeItem(name: string): CreateFlow201StepConsentScopesItem {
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
    text_key: `consent.scope.${name}`,
    ...(access !== "offline" && dot > 0 ? { group: name.slice(0, dot) } : {}),
    access,
    selected: access === "read" || access === "offline",
  };
}

/**
 * Whether an accept's `fields.scopes` is one the engine takes: a list of
 * requested scope names that, when the request asks for any API scope,
 * holds one. An accept that names none grants the preselected scopes, under
 * the same rule: a request for no scope that reads is refused.
 */
export function consentGrantAccepted(requested: readonly string[], chosen: unknown): boolean {
  if (chosen === undefined) {
    return consentGrantAccepted(
      requested,
      requested.filter((name) => consentScopeItem(name).selected),
    );
  }
  if (!Array.isArray(chosen) || !chosen.every((name) => typeof name === "string")) return false;
  if (!chosen.every((name) => requested.includes(name))) return false;
  const api = (names: readonly string[]) => names.filter((name) => name !== "offline_access");
  return api(requested).length === 0 || api(chosen).length > 0;
}
