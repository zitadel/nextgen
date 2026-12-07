import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";

import { nearestResidency, ResidencyService } from "@/lib/backend/services/residency";
import { answering, refusal } from "@tests/helpers/api-answers";

describe("ResidencyService.offered", () => {
  it("answers the residencies the server offers", async ({ server, client }) => {
    const offered = {
      residencies: [{ id: "eu", name: "Europe (EU + UK)", jurisdiction: "EU" }],
      required: true,
    };
    answering(server, "getResidencies", offered);

    await expect(new ResidencyService(client).offered()).resolves.toEqual(offered);
  });

  it("answers none for a server that does not know residencies", async ({ server, client }) => {
    answering(server, "getResidencies", refusal(404, "not_found"));

    await expect(new ResidencyService(client).offered()).resolves.toEqual({
      residencies: [],
      required: false,
    });
  });
});

describe("nearestResidency", () => {
  it.each([
    ["America/New_York", "us"],
    ["Europe/Zurich", "eu"],
    ["Asia/Tokyo", "eu"],
    ["", "eu"],
  ])("preselects by the time zone %s", (timeZone, expected) => {
    expect(nearestResidency(["eu", "us"], timeZone)).toBe(expected);
  });

  it("falls back to the first offered, and to none when none is", () => {
    expect(nearestResidency(["us"], "Europe/Zurich")).toBe("us");
    expect(nearestResidency([], "Europe/Zurich")).toBeUndefined();
  });
});
