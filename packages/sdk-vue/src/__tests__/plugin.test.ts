import { it } from "@zitadel/api-mock/vitest-browser";
import { _resetConfigForTesting } from "@zitadel/api/config";
import { getZitadelConfig } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { render, screen, waitFor } from "@testing-library/vue";
import { applySession } from "@zitadel/api-mock";
import { describe, expect } from "vitest";
import { createApp, defineComponent, h } from "vue";

import { useSession, zitadel } from "../index";

const PROJECT_ID = "vue-plugin";

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

const Name = defineComponent({
  setup() {
    const { session } = useSession();
    return () => h("span", { "data-testid": "name" }, session.value?.display ?? "none");
  },
});

describe("zitadel() plugin", () => {
  it("registers the project synchronously inside app.use", () => {
    _resetConfigForTesting();
    createApp({ render: () => null }).use(zitadel({ projectId: PROJECT_ID }));

    expect(getZitadelConfig()?.projectId).toBe(PROJECT_ID);
  });

  it("lets useSession read the project without an option", async () => {
    _resetConfigForTesting();
    createApp({ render: () => null }).use(zitadel({ projectId: PROJECT_ID }));
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    render(Name);

    await waitFor(() => {
      expect(screen.getByTestId("name").textContent).toBe("Bob");
    });
  });
});
