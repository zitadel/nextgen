import { describe, expect, vi } from "vitest";

import { it } from "@tests/fixtures";

import { ZitadelError } from "@/lib/errors";
import { chooseResidency } from "@/lib/residency";
import type { Questions } from "@/lib/ui/questions";
import { answering } from "@tests/helpers/api-answers";

const CLOUD = {
  residencies: [
    { id: "eu", name: "European Union", jurisdiction: "EU" },
    { id: "us", name: "United States", jurisdiction: "US" },
  ],
  required: true,
};
const SELF_HOSTED = { residencies: [], required: false };
const SERVER = "https://cloud.example.com";

describe("chooseResidency", () => {
  it("takes the residency --residency names", async ({ server, client }) => {
    answering(server, "getResidencies", CLOUD);

    await expect(
      chooseResidency({
        client,
        flag: "us",
        server: SERVER,
        ask: undefined,
        retry: "Run it again",
      }),
    ).resolves.toBe("us");
  });

  it("asks for none where the server keeps every project where it runs", async ({
    server,
    client,
  }) => {
    answering(server, "getResidencies", SELF_HOSTED);

    await expect(
      chooseResidency({
        client,
        flag: undefined,
        server: SERVER,
        ask: undefined,
        retry: "Run it again",
      }),
    ).resolves.toBeUndefined();
  });

  it.for([
    ["a residency the server does not offer", CLOUD, "ch"],
    ["a residency on a server that takes none", SELF_HOSTED, "eu"],
    ["no residency with nobody to ask", CLOUD, undefined],
  ] as const)("refuses %s", async ([, offered, flag], { server, client }) => {
    answering(server, "getResidencies", offered);

    const refused = chooseResidency({
      client,
      flag,
      server: SERVER,
      ask: undefined,
      retry: "Run it again",
    });

    await expect(refused).rejects.toBeInstanceOf(ZitadelError);
    await expect(refused).rejects.toMatchObject({
      code: "E_VALIDATION",
      details: { residencies: offered.residencies.map(({ id }) => id) },
    });
  });

  it("asks a person, with no residency preselected", async ({ server, client }) => {
    answering(server, "getResidencies", CLOUD);
    const select = vi.fn(async () => "eu");
    const ask = { select } as unknown as Questions;

    await expect(
      chooseResidency({ client, flag: undefined, server: SERVER, ask, retry: "Run it again" }),
    ).resolves.toBe("eu");
    expect(select).toHaveBeenCalledWith(
      expect.objectContaining({
        name: "residency",
        options: [
          { value: "eu", label: "European Union (eu)" },
          { value: "us", label: "United States (us)" },
        ],
      }),
    );
    expect(select).not.toHaveBeenCalledWith(
      expect.objectContaining({ initialValue: expect.anything() }),
    );
  });
});
