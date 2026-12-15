import { getPlatformProjectId } from "@/runtime/runtime";

/**
 * The console's screens are the same for the platform as for a project: a
 * route names the platform project's id (D42), and its screens call the
 * project's operations with it. The API has no such path: the platform is
 * `/api/v1/platform/…`, never `/api/v1/projects/<platform>/…`. This `fetch`
 * wrapper sends a request for the platform project's path to the platform's
 * own, which takes the same request and gives the same answer, and every
 * other request as it is. The console's own concern, not the SDK's: the API's
 * clients name the platform with its own operations (`queryPlatformUsers`).
 *
 * @param next - The fetch that sends the request.
 * @returns The fetch that puts the platform's requests on its path.
 */
export function platformPaths(next: typeof fetch): typeof fetch {
  return (input, init) => {
    return next(typeof input === "string" ? onThePlatform(input) : input, init);
  };
}

/**
 * `url` on the platform's own path when it is the platform project's, else
 * as it is.
 *
 * @param url - The request's URL.
 * @returns The URL to send.
 */
export function onThePlatform(url: string): string {
  const platform = getPlatformProjectId();
  if (!platform) {
    return url;
  }
  const marker = `/api/v1/projects/${encodeURIComponent(platform)}`;
  const at = url.indexOf(marker);
  if (at < 0) {
    return url;
  }
  const rest = url.slice(at + marker.length);
  if (rest !== "" && !rest.startsWith("/") && !rest.startsWith("?")) {
    return url;
  }
  return `${url.slice(0, at)}/api/v1/platform${rest}`;
}
