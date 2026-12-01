import { render } from "@qwik.dev/core";
import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import {
  describeHookCases,
  type HookGlue,
  type HookView,
} from "@zitadel/client-sdk-contract/hooks";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";

import { SessionProbe, UserProbe } from "./hooks-harness";

const glue: HookGlue = {
  reset() {
    document.body.replaceChildren();
    _resetConfigForTesting();
    _resetSessionStoresForTesting();
  },
  signIn() {
    applySession({
      project_id: "proj-1",
      user_id: "user-1",
      user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
    });
  },
  async mount(kind, options): Promise<HookView> {
    const configured = !options.withoutProject;
    if (configured) {
      configureZitadel({ projectId: "proj-1" });
    }
    const host = document.createElement("div");
    document.body.appendChild(host);
    await render(
      host,
      kind === "session" ? (
        <SessionProbe configured={configured} />
      ) : (
        <UserProbe configured={configured} />
      ),
    );
    const text = (id: string): string | null => {
      return host.querySelector(`[data-testid="${id}"]`)?.textContent ?? null;
    };
    return {
      status: () => text("status"),
      name: () => text("name"),
    };
  },
};

describeHookCases(glue);
