import { describe, expect, it, vi } from "vitest";

import { reloadOnStaleChunks } from "./stale-chunks";

function fakeWindow() {
  const events = new EventTarget();
  const storage = new Map<string, string>();
  const reload = vi.fn();
  const target = {
    addEventListener: events.addEventListener.bind(events),
    location: { reload } as unknown as Location,
    sessionStorage: {
      getItem: (key: string) => storage.get(key) ?? null,
      setItem: (key: string, value: string) => void storage.set(key, value),
    } as unknown as Storage,
  } as Pick<Window, "addEventListener" | "location" | "sessionStorage">;
  const fire = () => {
    const event = new Event("vite:preloadError", { cancelable: true });
    events.dispatchEvent(event);
    return event;
  };
  return { target, reload, fire };
}

describe("reloadOnStaleChunks", () => {
  it("reloads once when a chunk of an older deploy fails to load", () => {
    const { target, reload, fire } = fakeWindow();
    reloadOnStaleChunks(target, () => 100_000);
    expect(fire().defaultPrevented).toBe(true);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("lets the error through when it reloaded less than a minute ago", () => {
    const { target, reload, fire } = fakeWindow();
    let clock = 100_000;
    reloadOnStaleChunks(target, () => clock);
    fire();
    clock += 30_000;
    expect(fire().defaultPrevented).toBe(false);
    expect(reload).toHaveBeenCalledTimes(1);
    clock += 31_000;
    fire();
    expect(reload).toHaveBeenCalledTimes(2);
  });
});
