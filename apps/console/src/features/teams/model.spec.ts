import { describe, expect, it } from "vitest";
import { lifecycleOwner } from "./model";

const user = (metadata: Record<string, unknown>) => ({ id: "user_1", metadata });

describe("lifecycleOwner", () => {
  it("reads a null owner as self-owned", () => {
    expect(lifecycleOwner(user({ lifecycle_owner_team_id: null }), "team_1")).toEqual({
      kind: "self",
    });
  });

  it("reads the team on screen as this team", () => {
    expect(lifecycleOwner(user({ lifecycle_owner_team_id: "team_1" }), "team_1")).toEqual({
      kind: "this",
    });
  });

  it("names another team when the expansion resolved it, and keeps its id otherwise", () => {
    expect(
      lifecycleOwner(
        user({
          lifecycle_owner_team_id: "team_2",
          lifecycle_owner_team: { id: "team_2", name: "Acme Ops" },
        }),
        "team_1",
      ),
    ).toEqual({ kind: "other", teamId: "team_2", name: "Acme Ops" });
    expect(lifecycleOwner(user({ lifecycle_owner_team_id: "team_2" }), "team_1")).toEqual({
      kind: "other",
      teamId: "team_2",
      name: undefined,
    });
  });

  it("does not call a record without the owner field self-owned", () => {
    expect(lifecycleOwner(user({ status: "active" }), "team_1")).toEqual({ kind: "unknown" });
    expect(lifecycleOwner({ id: "user_1" }, "team_1")).toEqual({ kind: "unknown" });
  });
});
