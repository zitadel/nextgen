/**
 * Test fixture: what `GET /projects/{id}/configuration` answers. A spec serves
 * `NOTHING_APPLIED` for a project nothing has been applied to, or
 * `appliedConfiguration(...)` for one that serves a configuration.
 */

/** A project nothing has been applied to: no revision, nothing served anywhere. */
export const NOTHING_APPLIED = {
  revision: null,
  applied_at: null,
  message: null,
  git_sha: null,
  git_dirty: false,
  resources: [],
  origins: [],
};

/** A resource the configuration serves. */
export interface ServedResourceFixture {
  kind: string;
  handle: string;
  revision_id: string;
}

/**
 * A configuration served on `origins`: the revision, when and why it was
 * applied, and its resources. Every field may be overridden.
 */
export function appliedConfiguration(
  overrides: Partial<{
    revision: string;
    applied_at: string;
    message: string | null;
    git_sha: string | null;
    git_dirty: boolean;
    resources: ServedResourceFixture[];
    origins: string[];
  }> = {},
) {
  return {
    revision: `sha256:${"1ec73a9f04b2".padEnd(64, "0")}`,
    applied_at: "2026-07-08T09:00:00Z",
    message: null,
    git_sha: null,
    git_dirty: false,
    resources: [],
    origins: [],
    ...overrides,
  };
}
