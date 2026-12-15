import type { InputTransformerFn } from "orval";

const METHODS = ["get", "put", "post", "delete", "patch", "head", "options", "trace"] as const;

type PathItem = Partial<Record<(typeof METHODS)[number], Record<string, unknown>>>;

/**
 * Whether a path of the spec is one of the platform's operations generated
 * from a project's (`x-zitadel-platform-of`, apps/api/api/cmd/gen_platform_paths).
 */
export function isPlatformTwin(item: PathItem | undefined): boolean {
  return METHODS.some((method) => item?.[method]?.["x-zitadel-platform-of"] !== undefined);
}

/**
 * orval's input transformer: the client is generated from the project family
 * alone. The platform's generated operations are the project's, called with
 * `PLATFORM_PROJECT_ID`, which the fetch puts on the platform's `/platform`
 * path (`runtime/platform.ts`). The `/platform` paths written by hand are the
 * platform's own and stay.
 */
export const projectFamily: InputTransformerFn = (spec) => {
  const paths = (spec as { paths?: Record<string, PathItem> }).paths ?? {};
  for (const [path, item] of Object.entries(paths)) {
    if (isPlatformTwin(item)) {
      delete paths[path];
    }
  }
  return spec;
};
