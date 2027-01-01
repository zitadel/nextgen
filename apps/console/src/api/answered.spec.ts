import { http, HttpResponse } from "msw";
import { afterEach, describe, expect, it, vi } from "vitest";

import { server } from "@/test/msw";

import { api, onAnswered } from "./zitadel";

const TEAM_URL = "http://localhost/api/v1/projects/proj_1/teams/team_1";

const stops: (() => void)[] = [];

function listen(listener: (operation: string) => void = vi.fn()) {
  stops.push(onAnswered(listener));
  return listener;
}

afterEach(() => {
  for (const stop of stops.splice(0)) stop();
});

describe("onAnswered", () => {
  it("names the operation the server answered with success", async () => {
    server.use(http.get(TEAM_URL, () => HttpResponse.json({ id: "team_1", name: "Core" })));
    const listener = listen();

    await api.getTeam("proj_1", "team_1");

    expect(listener).toHaveBeenCalledExactlyOnceWith("getTeam");
  });

  it("names nothing for a call the server refused", async () => {
    server.use(http.get(TEAM_URL, () => new HttpResponse(null, { status: 403 })));
    const listener = listen();

    await expect(api.getTeam("proj_1", "team_1")).rejects.toThrow();

    expect(listener).not.toHaveBeenCalled();
  });

  it("keeps the call's answer when a listener throws", async () => {
    server.use(http.get(TEAM_URL, () => HttpResponse.json({ id: "team_1", name: "Core" })));
    listen(() => {
      throw new Error("listener failed");
    });
    const second = listen();

    await expect(api.getTeam("proj_1", "team_1")).resolves.toMatchObject({
      id: "team_1",
    });
    expect(second).toHaveBeenCalledExactlyOnceWith("getTeam");
  });

  it("stops when told to", async () => {
    server.use(http.get(TEAM_URL, () => HttpResponse.json({ id: "team_1", name: "Core" })));
    const listener = vi.fn();
    onAnswered(listener)();

    await api.getTeam("proj_1", "team_1");

    expect(listener).not.toHaveBeenCalled();
  });
});
