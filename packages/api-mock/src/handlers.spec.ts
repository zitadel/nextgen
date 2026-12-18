import type { CreateFlow201 } from "@zitadel/api/generated/model";
import { createFlow, submitFlowStep } from "@zitadel/api/generated/endpoints/zitadelNextGen";
import { ZitadelClient } from "@zitadel/api/runtime/client";
import { describe, expect } from "vitest";

import { it } from "./vitest.js";

const PROJECT_ID = "proj_demo";
const client = new ZitadelClient({ baseUrl: "http://localhost" });

/**
 * A minimal flow response that shows the named step, with no fields to fill in.
 *
 * @param name - The wire name of the step.
 * @returns The flow response.
 */
function flowAt(name: CreateFlow201["step"]["name"]): CreateFlow201 {
  return {
    id: "flow_served",
    session_id: "sess_served",
    session_token: "tok_served",
    step: { name, texts: { title_key: `${name}.title` }, fields: [], actions: [], gates: {} },
  };
}

describe("setupMockHandlers serveSteps", () => {
  it("answers flow responses with the served steps in order, then repeats the last", async ({
    mock,
  }) => {
    mock.serveSteps([flowAt("identifier"), flowAt("password")]);

    const start = await createFlow(client, PROJECT_ID, { purpose: "login" });
    expect(start.step.name).toBe("identifier");

    const next = await submitFlowStep(client, PROJECT_ID, start.id, {
      session_token: start.session_token,
      action: "submit",
      fields: { email: "alice@example.com" },
    });
    expect(next.step.name).toBe("password");

    const again = await submitFlowStep(client, PROJECT_ID, start.id, {
      session_token: next.session_token,
      action: "submit",
      fields: {},
    });
    expect(again.step.name).toBe("password");
  });

  it("drops the served steps on reset, so a fresh flow shows the mock's own step", async ({
    mock,
  }) => {
    mock.serveSteps([flowAt("password")]);
    mock.reset();

    const start = await createFlow(client, PROJECT_ID, { purpose: "login" });
    expect(start.step.name).toBe("identifier");
  });
});
