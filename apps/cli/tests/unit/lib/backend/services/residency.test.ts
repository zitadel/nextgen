import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";

import { ResidencyService } from "@/lib/backend/services/residency";
import { answering, refusal } from "@tests/helpers/api-answers";

describe("ResidencyService.offered", () => {
  it("answers the residencies the server offers", async ({ server, client }) => {
    const offered = {
      residencies: [{ id: "eu", name: "European Union", jurisdiction: "EU" }],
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
