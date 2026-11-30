import { createSession } from "../index";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { renderToString } from "solid-js/web";
import { beforeEach, describe, expect, it } from "vitest";

function Status() {
  const session = createSession({ project: configureZitadel({ projectId: "proj-1" }) });
  return <span>{session.status}</span>;
}

beforeEach(() => {
  _resetConfigForTesting();
});

describe("createSession() on the server", () => {
  it("renders the loading status", () => {
    expect(renderToString(() => <Status />)).toContain("loading");
  });
});
