/**
 * Whether `host` names this machine, that is, whether a connection to it never
 * leaves the computer.
 *
 * Four forms count as loopback: the name `localhost`, any DNS name under
 * `.localhost` (RFC 2606), any address in the IPv4 loopback block
 * `127.0.0.0/8` (not just `127.0.0.1`), and the IPv6 address `::1`. The IPv6
 * address is accepted with or without brackets, because a URL's `hostname`
 * keeps them (`new URL("http://[::1]:8080").hostname` is `"[::1]"`) while
 * tools such as `lsof` print it bare. Matches the server's
 * `IsLoopbackOrigin` host rules.
 *
 * It looks at the text only. It does not resolve names, so `localhost.example.com`
 * is not loopback and a wildcard bind address such as `*` or `0.0.0.0` is not
 * either: whether a wildcard listener also serves loopback is the caller's
 * call to make.
 *
 * @param host A bare host name or address, without a port or a scheme.
 * @returns `true` when the host is a loopback name or address.
 *
 * @example
 * isLoopbackHost("localhost"); // true
 * isLoopbackHost("app.localhost"); // true
 * isLoopbackHost("127.0.0.2"); // true
 * isLoopbackHost("[::1]"); // true
 * isLoopbackHost("10.0.0.1"); // false
 */
export function isLoopbackHost(host: string): boolean {
  return (
    host === "localhost" ||
    host.endsWith(".localhost") ||
    host === "::1" ||
    host === "[::1]" ||
    /^127(\.\d{1,3}){3}$/.test(host)
  );
}

/**
 * The names a local server answers on: `start` records `localhost`, which is one of these.
 */
const LOCAL_SERVER_HOSTS: ReadonlySet<string> = new Set(["localhost", "127.0.0.1", "[::1]"]);

/**
 * Whether two URLs name the same local server. `localhost`, `127.0.0.1` and `[::1]` are one host
 * here: `start` records `localhost`, and a developer may pass `--server http://127.0.0.1:8080` for
 * the same process. Any other loopback address, such as `127.0.0.2`, is another listener, which a
 * local admin's password must never be sent to.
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
