/**
 * The project a request's path names: the segment after `/projects/`, for a
 * project's own path and for the platform's paths about one project alike.
 *
 * @param url - The request's URL.
 * @returns The project id, or `null` for a path outside a project.
 */
export function projectOf(url: string | URL): string | null {
  const { pathname } = typeof url === "string" ? new URL(url) : url;
  const match = /\/projects\/([^/]+)/.exec(pathname);
  return match?.[1] === undefined ? null : decodeURIComponent(match[1]);
}

/**
 * A request's parameters with the project its path names among them, as
 * `project_id`: what a spec asserts the request was scoped to, wherever the
 * request carries it.
 *
 * @param url - The request's URL.
 * @returns The query parameters, and `project_id` from the path.
 */
export function scopedParams(url: string | URL): URLSearchParams {
  const params = new URL(url).searchParams;
  const project = projectOf(url);
  if (project !== null && !params.has("project_id")) params.set("project_id", project);
  return params;
}
