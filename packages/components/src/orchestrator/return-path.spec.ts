import { afterEach, describe, expect, it } from "vitest";

import { returnPathFromLocation, safeReturnPath, signedOutDestination } from "./return-path.js";

const PAGE = "https://app.example.com/login?next=%2Fdashboard";

describe("safeReturnPath", () => {
  it.each([
    ["/dashboard", "/dashboard"],
    ["/", "/"],
    ["/admin/users?tab=roles#top", "/admin/users?tab=roles#top"],
    ["/a/../dashboard", "/dashboard"],
    ["/%2F%2Fevil.example", "/%2F%2Fevil.example"],
  ])("returns %j as %j", (value, path) => {
    expect(safeReturnPath(value, PAGE)).toBe(path);
  });

  it.each([
    ["nothing", null],
    ["an empty value", ""],
    ["a relative path", "dashboard"],
    ["a protocol-relative URL", "//evil.example"],
    ["a protocol-relative URL with a path", "//evil.example/dashboard"],
    ["an absolute URL on another origin", "https://evil.example/dashboard"],
    ["an absolute URL on the same origin", "https://app.example.com/dashboard"],
    ["a javascript: URL", "javascript:alert(document.domain)"],
    ["a data: URL", "data:text/html,<script>alert(1)</script>"],
    ["a backslash after the slash", "/\\evil.example"],
    ["a leading backslash", "\\\\evil.example"],
    ["a backslash further in", "/dashboard\\..\\..\\evil"],
    ["a tab between the slashes", "/\t/evil.example"],
    ["a newline between the slashes", "/\n/evil.example"],
    ["a carriage return", "/\r/evil.example"],
    ["a NUL", "/dashboard\u0000"],
    ["a DEL", "/dashboard\u007f"],
    ["a leading space", " /dashboard"],
    ["a dot segment that collapses to two slashes", "/.//evil.example"],
    ["an encoded dot segment that collapses to two slashes", "/%2e//evil.example"],
    ["a parent segment that collapses to two slashes", "/a/..//evil.example"],
  ])("refuses %s", (_, value) => {
    expect(safeReturnPath(value, PAGE)).toBeUndefined();
  });
});

describe("returnPathFromLocation", () => {
  afterEach(() => {
    history.replaceState(null, "", "/");
  });

  it("reads the page's next query parameter", () => {
    history.replaceState(null, "", "/login?next=%2Fdashboard%3Ftab%3Droles");

    expect(returnPathFromLocation()).toBe("/dashboard?tab=roles");
  });

  it("refuses a next parameter that names another host", () => {
    history.replaceState(null, "", "/login?next=%2F%2Fevil.example");

    expect(returnPathFromLocation()).toBeUndefined();
  });

  it("is undefined when the page has no next parameter", () => {
    history.replaceState(null, "", "/login?flow=flow_123");

    expect(returnPathFromLocation()).toBeUndefined();
  });
});

describe("signedOutDestination", () => {
  const SITE = "https://app.example.com";

  it.each([
    [
      "an absolute path",
      "/login",
      "/app/settings?tab=a",
      "/",
      "/login?next=%2Fapp%2Fsettings%3Ftab%3Da",
    ],
    [
      "a path on a page with a hash",
      "/login",
      "/app/reports#top",
      "/",
      "/login?next=%2Fapp%2Freports%23top",
    ],
    ["a path with its own query", "/login?lang=de", "/app", "/", "/login?lang=de&next=%2Fapp"],
    ["a path that already has a next", "/login?next=%2Fold", "/app", "/", "/login?next=%2Fapp"],
    ["a hash route", "#/login", "/#/dashboard", "/", "/?next=%2F%23%2Fdashboard#/login"],
    ["a path to a hash route", "/#/login", "/#/settings", "/", "/?next=%2F%23%2Fsettings#/login"],
    [
      "a relative path under a base href",
      "login",
      "/app/admin/users",
      "/app/",
      "/app/login?next=%2Fapp%2Fadmin%2Fusers",
    ],
    ["an absolute URL on this site", `${SITE}/login`, "/app", "/", "/login?next=%2Fapp"],
  ])("sends %s to the target with this page as next", (_, target, page, base, expected) => {
    expect(signedOutDestination(target, `${SITE}${page}`, `${SITE}${base}`)).toBe(
      `${SITE}${expected}`,
    );
  });

  it("keeps a target that collapses to two slashes on this site", () => {
    expect(signedOutDestination("/.//other.example/login", `${SITE}/app`, `${SITE}/`)).toBe(
      `${SITE}//other.example/login?next=%2Fapp`,
    );
  });

  it("sends a target under a base on another origin without this page", () => {
    expect(signedOutDestination("/login", `${SITE}/app`, "https://cdn.example.com/")).toBe(
      "https://cdn.example.com/login",
    );
  });

  it("sends a target on another origin as it is, without this page", () => {
    expect(signedOutDestination("https://id.example.com/login", `${SITE}/app`, `${SITE}/`)).toBe(
      "https://id.example.com/login",
    );
  });

  it.each([
    ["the page is the target", "/login", "/login?next=%2Fapp"],
    ["the hash route is the target", "#/login", "/#/login"],
    ["the target differs only by its query", "/login?lang=de", "/login"],
  ])("stays when %s", (_, target, page) => {
    expect(signedOutDestination(target, `${SITE}${page}`, `${SITE}/`)).toBeUndefined();
  });

  it("stays when the target is not a URL", () => {
    expect(signedOutDestination("http://[", `${SITE}/app`, `${SITE}/`)).toBeUndefined();
  });
});
