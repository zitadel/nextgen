/**
 * Test fixture: what `GET /projects/{id}/configuration` answers. A spec serves
 * `NOTHING_APPLIED` for a project nothing has been applied to, or
 * `appliedConfiguration(...)` for one that serves a configuration.
 */

/** A project nothing has been applied to: no version, nothing served anywhere. */
export const NOTHING_APPLIED = {
  version: null,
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
 * A configuration served on `origins`: the version, when and why it was
 * applied, and its resources. Every field may be overridden.
 */
export function appliedConfiguration(
  overrides: Partial<{
    version: string;
    applied_at: string;
    message: string | null;
    git_sha: string | null;
    git_dirty: boolean;
    resources: ServedResourceFixture[];
    origins: string[];
  }> = {},
) {
  return {
    version: "dep_01KX3RG8A7F0N9WD3P2E4YM5C2",
    applied_at: "2026-07-08T09:00:00Z",
    message: null,
    git_sha: null,
    git_dirty: false,
    resources: [],
    origins: [],
    ...overrides,
  };
}
