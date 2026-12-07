import { expect, test } from "vitest";

import { announceSessionChange, onSessionChange, SESSION_CHANNEL_NAME } from "./session-channel";

test("names the channel after the product, not the codename", () => {
  expect(SESSION_CHANNEL_NAME).toBe("zitadel-session");
});

test("announces nothing on a server, where there is no channel to post on", () => {
  expect(() => {
    announceSessionChange("signed-in");
    announceSessionChange("signed-out");
  }).not.toThrow();
});

test("listens to nothing on a server, and the function it returns stops cleanly", () => {
  const stop = onSessionChange(() => {});

  expect(typeof stop).toBe("function");
  expect(() => {
    stop();
  }).not.toThrow();
});
