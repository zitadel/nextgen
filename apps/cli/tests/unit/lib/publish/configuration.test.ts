import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";

import { PublishedConfiguration } from "@/lib/publish/configuration";
import { answering, projectOf } from "@tests/helpers/api-answers";
import { aLiveConfiguration, PROJECT_ID } from "@tests/helpers/records";

describe("PublishedConfiguration.fetchLive", () => {
  it("answers what the project serves", async ({ server, client }) => {
    const live = aLiveConfiguration({
      resources: [{ kind: "schema", handle: "human-user", revision_id: "sch_1" }],
    });
    answering(server, "getConfiguration", live);

    const served = await new PublishedConfiguration(client, PROJECT_ID).fetchLive();

    expect(served).toEqual(live);
  });

  it("reads it from the project", async ({ server, client }) => {
    const read = answering(server, "getConfiguration", aLiveConfiguration());

    await new PublishedConfiguration(client, PROJECT_ID).fetchLive();

    expect(
      read.map(({ url }) => {
        return projectOf(url);
      }),
    ).toEqual([PROJECT_ID]);
  });
});

describe("PublishedConfiguration.placeRevision", () => {
  it("answers a schema's document", async ({ server, client }) => {
    answering(server, "getSchema", { schema: { objectType: "human-user" } });

    const document = await new PublishedConfiguration(client, PROJECT_ID).fetchRevision(
      "schema",
      "sch_1",
    );

    expect(document).toEqual({ objectType: "human-user" });
  });

  it("answers a flow's definition", async ({ server, client }) => {
    answering(server, "getFlowDefinition", { flow_definition: { name: "default-login" } });

    const document = await new PublishedConfiguration(client, PROJECT_ID).fetchRevision(
      "flow_definition",
      "flowdef_1",
    );

    expect(document).toEqual({ name: "default-login" });
  });

  it.for(["branding", "idp", "policy"] as const)(
    "answers nothing for a %s, which has no file on disk yet",
    async (kind, { client }) => {
      const document = await new PublishedConfiguration(client, PROJECT_ID).fetchRevision(
        kind,
        "rev_1",
      );

      expect(document).toBeUndefined();
    },
  );
});
