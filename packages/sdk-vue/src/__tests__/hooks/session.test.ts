import { it } from "@zitadel/api-mock/vitest-browser";
import { sessionStore } from "@zitadel/sdk-core/session";
import { render, waitFor } from "@testing-library/vue";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { applySession } from "@zitadel/api-mock";
import { describe, expect } from "vitest";
import { createSSRApp, defineComponent, effectScope, h, onMounted, shallowRef } from "vue";
import { renderToString } from "vue/server-renderer";

import { type ZitadelSessionResult, useSession } from "../../index";

const PROJECT_ID = "vue-session";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

const Status = defineComponent({
  setup() {
    const { status } = useSession();
    return () => h("span", status.value);
  },
});

const Name = defineComponent({
  setup() {
    const { session } = useSession();
    return () => h("span", session.value?.display ?? "…");
  },
});

const LateStatus = defineComponent({
  setup() {
    const late = shallowRef<ZitadelSessionResult | null>(null);
    onMounted(() => {
      late.value = useSession();
    });
    return () => {
      return h("span", late.value?.status.value ?? "not called");
    };
  },
});

describe("useSession()", () => {
  it("renders loading, then the signed-out status the mock answers", async () => {
    const { container, findByText, unmount } = render(Status);

    expect(container.textContent).toBe("loading");
    expect(await findByText("unauthenticated")).toBeTruthy();
    unmount();
  });

  it("shows the session when it is called after the component mounted", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const { findByText, unmount } = render(LateStatus);

    expect(await findByText("authenticated")).toBeTruthy();
    unmount();
  });

  it("shows the same status in every component", async () => {
    applySession(null);
    await sessionStore().refresh();
    const App = defineComponent({
      setup: () => () => [1, 2, 3].map(() => h(Status)),
    });

    const { findAllByText, unmount } = render(App);

    expect(await findAllByText("unauthenticated")).toHaveLength(3);
    unmount();
  });

  it("refresh() updates every component and resolves with the new snapshot", async () => {
    applySession(null);
    await sessionStore().refresh();
    const first = effectScope();
    const second = effectScope();
    const a = first.run(() => useSession())!;
    const b = second.run(() => useSession())!;
    await waitFor(() => {
      expect(b.status.value).toBe("unauthenticated");
    });

    applySession(SIGNED_IN);
    const snapshot = await a.refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    expect(a.status.value).toBe("authenticated");
    expect(b.status.value).toBe("authenticated");
    first.stop();
    second.stop();
  });

  it("shows the signed-in user the mock answers", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();

    const { findByText, unmount } = render(Name);

    expect(await findByText("Bob")).toBeTruthy();
    unmount();
  });

  it("shows the signed-in user in every component", async () => {
    applySession(SIGNED_IN);
    await sessionStore().refresh();
    const App = defineComponent({
      setup: () => () => [1, 2, 3].map(() => h(Name)),
    });

    const { findAllByText, unmount } = render(App);

    expect(await findAllByText("Bob")).toHaveLength(3);
    unmount();
  });

  it("renders the loading status on the server", async () => {
    const html = await renderToString(createSSRApp(Status));

    expect(html).toContain("loading");
  });
});
