/**
 * When a credential may travel over plain HTTP. One rule for every sender of
 * the CLI: the backend client, the sign-in's own requests, and the MCP
 * endpoint `project create` writes into `.mcp.json`.
 */

/**
 * The variable that lets a credential travel over plain HTTP to a server that
 * is not on this machine, for a network the person trusts: a container
 * network, a VPN. Only the exact value `1` opens it. It is read from the
 * process environment alone, as `ZITADEL_TOKEN` is, never from a project's
 * `.env` files: a file in the folder can name any server, and must not be
 * able to downgrade how a credential travels to it too.
 */
const ALLOW_INSECURE_HTTP = "ZITADEL_ALLOW_INSECURE_HTTP";

/**
 * Whether `host` names this machine, that is, whether a connection to it never
 * leaves the computer.
 *
 * Four forms count as loopback: the name `localhost`, any DNS name under
 * `.localhost` (RFC 6761), any address in the IPv4 loopback block
 * `127.0.0.0/8` (not just `127.0.0.1`), and the IPv6 address `::1`. The IPv6
 * address is accepted with or without brackets, because a URL's `hostname`
 * keeps them (`new URL("http://[::1]:8080").hostname` is `"[::1]"`) while
 * tools such as `lsof` print it bare. Matches the server's
 * `IsLoopbackOrigin` host rules.
 *
 * It looks at the text only. It does not resolve names, so `localhost.example.com`
 * is not loopback and a wildcard bind address such as `*` or `0.0.0.0` is not
 * either: whether a wildcard listener also serves loopback is the caller's
 * call to make. Two rarer spellings of this machine are not loopback here
 * either, on purpose, as they are not on the server: the absolute name
 * `localhost.`, which a resolver may look up in DNS, and an IPv4-mapped
 * address such as `[::ffff:127.0.0.1]`.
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
 * Whether a request to `url` would carry a credential off this machine
 * unencrypted, where anyone on the network between could read it and act
 * with it. A loopback address never leaves the computer, so a local server
 * keeps working over HTTP, and `ZITADEL_ALLOW_INSECURE_HTTP=1` in the process
 * environment lets it through on a network the person trusts. An address
 * that cannot be read as a URL but starts with `http:` (`http:`, `http:/`,
 * `http://`) counts as plain HTTP off this machine, so a malformed one is
 * refused rather than let through.
 *
 * @param url - Where the request goes.
 * @returns Whether a credential sent there would cross the network in clear.
 */
export function sendsInClear(url: string): boolean {
  if (process.env[ALLOW_INSECURE_HTTP] === "1") {
    return false;
  }
  if (!URL.canParse(url)) {
    return /^\s*http:/i.test(url);
  }
  const { protocol, hostname } = new URL(url);
  return protocol === "http:" && !isLoopbackHost(hostname);
}

/**
 * The server a refusal names: the origin of `url`, or `url` itself when it
 * cannot be read as one.
 *
 * @param url - Where the request was going.
 * @returns The server to name.
 */
export function serverOf(url: string): string {
  return URL.canParse(url) ? new URL(url).origin : url;
}
