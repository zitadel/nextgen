import { readFileSync } from "node:fs";

import { DEFAULT_FLOW_SCHEMA_URI } from "@zitadel/config/defaults";
import { test } from "@zitadel/testing/playwright";

/**
 * Replaces the project's shipped flow with one that offers a passkey
 * enrollment before the password is checked. The config runs this after the
 * specs that expect the shipped flow, and the passkey enrollment specs after
 * it.
 */
test("deploy the passkey enrollment flow", async ({ zitadel }) => {
  const { api, handle } = zitadel;
  const project_id = handle.projectId;
  const flow = await api.publishFlowDefinition({
    project_id,
    schema_uri: DEFAULT_FLOW_SCHEMA_URI,
    flow_definition: JSON.parse(
      readFileSync(new URL("passkey-enrollment-flow.json", import.meta.url), "utf8"),
    ),
  });
  // A release holds only the pointers it names: keep the bootstrapped schema.
  const release = await api.createRelease(
    {
      pointers: [
        { kind: "schema", revision_id: handle.schemaId },
        { kind: "flow_definition", revision_id: flow.id },
      ],
    },
    { project_id },
  );
  await api.createDeployment({ release_id: release.id, targets: "primary" }, { project_id });
});
