import { operations } from "@zitadel/api/generated/operations";
import { describe, expect, it } from "vitest";

import {
  excludedOperations,
  pendingWriteOperations,
  selfReadOperations,
  selfStores,
} from "./me.js";

const selfOperations = operations.filter(
  (entry) => entry.auth === "session" && /^\/(users|sessions)\/me(\/|$)/.test(entry.path),
);

describe("self-scoped operations", () => {
  it.each(selfOperations.map((entry) => [entry.id]))(
    "%s is a store, a pending write or an excluded read",
    (id) => {
      const covered: readonly string[] = [
        ...selfReadOperations,
        ...pendingWriteOperations,
        ...Object.keys(excludedOperations),
      ];
      expect(covered).toContain(id);
    },
  );

  it("exposes a store for every read in the list", () => {
    expect(Object.keys(selfStores).sort()).toEqual([...selfReadOperations].sort());
  });

  it.each(selfReadOperations.map((id) => [id]))("%s is a GET operation", (id) => {
    const entry = operations.find((op) => op.id === id);
    expect(entry?.method).toBe("GET");
  });

  it("reports a read as an error, not a throw, before configureZitadel() runs", async () => {
    const store = selfStores.getMyUser();
    const snapshot = await store.refresh();
    expect(snapshot.status).toBe("error");
  });

  it.each(pendingWriteOperations.map((id) => [id]))("%s changes data", (id) => {
    const entry = operations.find((op) => op.id === id);
    expect(entry?.method).not.toBe("GET");
  });
});
