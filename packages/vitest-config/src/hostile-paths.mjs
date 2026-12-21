/**
 * Strings a browser can turn into a navigation to another host, or that name one outright. Every
 * place that decides whether a string is a local path must refuse every one, whether it judges
 * the text alone or resolves it against a real address.
 */
export const HOSTILE_PATHS = [
  ["a protocol-relative URL", "//evil.example"],
  ["a protocol-relative URL with a path", "//evil.example/dashboard"],
  ["a backslash after the slash", "/\\evil.example"],
  ["two leading backslashes", "\\\\evil.example"],
  ["a backslash further in", "/dashboard\\..\\..\\evil"],
  ["a tab between the slashes", "/\t/evil.example"],
  ["a line feed between the slashes", "/\n/evil.example"],
  ["a carriage return between the slashes", "/\r/evil.example"],
  ["a NUL", "/dashboard\u0000"],
  ["a unit separator", "/dashboard\u001f"],
  ["a DEL", "/dashboard\u007f"],
  ["a dot segment that collapses to two slashes", "/.//evil.example"],
  ["a parent segment that collapses to two slashes", "/a/..//evil.example"],
  ["a parent segment at the root", "/..//evil.example"],
  ["an encoded dot segment that collapses to two slashes", "/%2e//evil.example"],
  ["a mixed-case encoded parent segment", "/x/%2E%2e//evil.example"],
  ["a half-encoded parent segment", "/.%2e//evil.example"],
  ["an absolute URL on another origin", "https://evil.example/dashboard"],
  ["an absolute URL with userinfo", "https://user:pass@evil.example/"],
  ["userinfo without a scheme", "user@evil.example"],
  ["a javascript: URL", "javascript:alert(document.domain)"],
  ["a data: URL", "data:text/html,<script>alert(1)</script>"],
  ["a relative path", "dashboard"],
  ["a percent-encoded slash pair without a leading slash", "%2F%2Fevil.example"],
  ["a leading space", " /dashboard"],
  ["an empty string", ""],
];

/**
 * Paths that are local under both rules, as `[name, value, resolved]`: `resolved` is the path with
 * its query and fragment as a browser reads it.
 */
export const LOCAL_PATHS = [
  ["the root", "/", "/"],
  ["a path", "/dashboard", "/dashboard"],
  ["a trailing slash", "/login/", "/login/"],
  ["a query and a fragment", "/admin/users?tab=roles#top", "/admin/users?tab=roles#top"],
  ["an encoded slash pair", "/%2F%2Fevil.example", "/%2F%2Fevil.example"],
  ["a URL in the query", "/login?return=//evil.example", "/login?return=//evil.example"],
  ["a URL in the fragment", "/dashboard#//evil.example", "/dashboard#//evil.example"],
];

/**
 * Paths with a dot or empty segment that stays on the site. A value judged by its text alone, such
 * as a login path in the configuration, refuses them. A value resolved against a real address,
 * such as a `next` query parameter, accepts them as `[name, value, resolved]`.
 */
export const DOT_SEGMENT_PATHS = [
  ["a parent segment that stays a path", "/a/../dashboard", "/dashboard"],
  ["a dot segment", "/./dashboard", "/dashboard"],
  ["an encoded dot segment", "/%2e/dashboard", "/dashboard"],
  ["an empty segment", "/a//b", "/a//b"],
];
