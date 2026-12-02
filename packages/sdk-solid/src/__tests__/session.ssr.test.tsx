import { createSession } from "../index";
import { renderToString } from "solid-js/web";
import { beforeEach, describe, expect, it } from "vitest";

function Status() {
  const session = createSession({ project: { proxyPath: "/__nextgen", projectId: "proj-1" } });
  return <span>{session.status}</span>;
}

beforeEach(() => {});

describe("createSession() on the server", () => {
  it("renders the loading status", () => {
    expect(renderToString(() => <Status />)).toContain("loading");
  });
});
