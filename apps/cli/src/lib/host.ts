/**
 * Whether `host` names this machine. The rule lives with the backend, whose
 * client refuses to send a credential over plain HTTP anywhere else, and is
 * the one every caller uses.
 */
export { isLoopbackHost } from "@/lib/backend/plain-http";

/**
 * The three usual names for this machine, which {@link sameLocalServer} treats as one host.
 */
const LOCAL_SERVER_HOSTS: ReadonlySet<string> = new Set(["localhost", "127.0.0.1", "[::1]"]);

/**
 * Whether two URLs name the same local server. `localhost`, `127.0.0.1` and `[::1]` are one host
 * here, because people write any of them for a server on their own machine. Any other loopback
 * address, such as `127.0.0.2`, counts as another host, since another program can listen on it.
 *
 * @param a - One URL.
 * @param b - The other URL.
 * @returns Whether both name the same host, protocol and port.
 */
export function sameLocalServer(a: string, b: string): boolean {
  try {
    const [left, right] = [new URL(a), new URL(b)];
    const sameHost =
      left.hostname === right.hostname ||
      (LOCAL_SERVER_HOSTS.has(left.hostname) && LOCAL_SERVER_HOSTS.has(right.hostname));
    return sameHost && left.protocol === right.protocol && left.port === right.port;
  } catch {
    return false;
  }
}
