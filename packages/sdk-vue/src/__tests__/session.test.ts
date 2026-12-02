import { it } from "@zitadel/api-mock/vitest-browser";
import { render, waitFor } from "@testing-library/vue";
import type { ZitadelProject } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { sessionStore } from "@zitadel/sdk-core/session";
import { afterEach, beforeEach, describe, expect } from "vitest";
import { createSSRApp, defineComponent, effectScope, h } from "vue";
import { renderToString } from "vue/server-renderer";

import { useSession, useUser } from "../index";

const Status = defineComponent({
  props: { project: { type: Object as () => ZitadelProject, required: true } },
  setup(props) {
    const { status } = useSession({ project: props.project });
    return () => h("span", status.value);
  },
});

const Name = defineComponent({
  props: { project: { type: Object as () => ZitadelProject, required: true } },
  setup(props) {
    const { session } = useSession({ project: props.project });
    return () => h("span", session.value?.display ?? "…");
  },
});

const NoProject = defineComponent({
  setup() {
    const { status, error } = useSession();
    return () => h("span", `${status.value}:${error.value?.code ?? ""}`);
  },
});

beforeEach(() => {});

afterEach(() => {});

describe("useSession()", () => {
  it("renders loading, then the signed-out status the mock answers", async () => {
    const project = { proxyPath: "/__nextgen", projectId: "t0-0" };

    const { container, findByText } = render(Status, { props: { project } });

    expect(container.textContent).toBe("loading");
    expect(await findByText("unauthenticated")).toBeTruthy();
  });

  it("renders loading, then the signed-in user the mock answers", async () => {
    applySession({
      project_id: "t1-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const project = { proxyPath: "/__nextgen", projectId: "t1-0" };

    const { container, findByText } = render(Name, { props: { project } });

    expect(container.textContent).toBe("…");
    expect(await findByText("Bob")).toBeTruthy();
  });

  it("keeps destructured refs reactive", async () => {
    applySession({
      project_id: "t2-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const project = { proxyPath: "/__nextgen", projectId: "t2-0" };
    const scope = effectScope();
    const { status, session, error, isRefreshing } = scope.run(() => useSession({ project }))!;

    expect(status.value).toBe("loading");
    await waitFor(() => expect(status.value).toBe("authenticated"));

    expect(session.value).toMatchObject({ userId: "user-1", display: "Bob" });
    expect(error.value).toBeNull();
    expect(isRefreshing.value).toBe(false);
    scope.stop();
  });

  it("reports a missing project as an error, never as signed out", async () => {
    const { findByText } = render(NoProject);

    expect(await findByText("error:session.no_project")).toBeTruthy();
  });

  it("shows the same status in every component of the same project", async () => {
    const project = { proxyPath: "/__nextgen", projectId: "t4-0" };
    const App = defineComponent({
      setup: () => () => [1, 2, 3].map(() => h(Status, { project })),
    });

    const { findAllByText } = render(App);

    expect(await findAllByText("unauthenticated")).toHaveLength(3);
  });

  it("refresh() resolves with the new snapshot and updates the refs", async () => {
    const project = { proxyPath: "/__nextgen", projectId: "t5-0" };
    const scope = effectScope();
    const { status, refresh } = scope.run(() => useSession({ project }))!;
    await waitFor(() => expect(status.value).toBe("unauthenticated"));

    applySession({
      project_id: "t5-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const snapshot = await refresh();

    expect(snapshot).toMatchObject({ status: "authenticated" });
    expect(status.value).toBe("authenticated");
    scope.stop();
  });

  it("reads a session of another project as signed out", async () => {
    applySession({
      project_id: "t6-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    const project = { proxyPath: "/__nextgen", projectId: "t6-1" };
    const scope = effectScope();
    const { status, session } = scope.run(() => useSession({ project }))!;

    await waitFor(() => expect(status.value).toBe("unauthenticated"));

    expect(session.value).toBeNull();
    scope.stop();
  });

  it("stops updating once its scope is destroyed", async () => {
    const project = { proxyPath: "/__nextgen", projectId: "t7-0" };
    const scope = effectScope();
    const { status } = scope.run(() => useSession({ project }))!;
    await waitFor(() => expect(status.value).toBe("unauthenticated"));

    scope.stop();
    applySession({
      project_id: "t7-0",
      user_id: "user-1",
      user: {
        user_id: "user-1",
        identifier: "bob@example.com",
        display: "Bob",
      },
    });
    await sessionStore({ project }).refresh();

    expect(status.value).toBe("unauthenticated");
  });

  it("renders the loading status on the server", async () => {
    const project = { proxyPath: "/__nextgen", projectId: "t8-0" };

    const html = await renderToString(createSSRApp(Status, { project }));

    expect(html).toContain("loading");
  });
});

describe("useSession() outside a component", () => {
  it("throws, because its subscription could never be removed", () => {
    const project = { proxyPath: "/__nextgen", projectId: "t9-0" };

    expect(() => useSession({ project })).toThrow(/in an effect scope/);
  });

  it("works inside an effect scope", () => {
    const project = { proxyPath: "/__nextgen", projectId: "t10-0" };
    const scope = effectScope();

    expect(() => scope.run(() => useSession({ project }))).not.toThrow();
    scope.stop();
  });
});

describe("useUser() outside a component", () => {
  it("throws, because its subscription could never be removed", () => {
    const project = { proxyPath: "/__nextgen", projectId: "proj-1" };

    expect(() => useUser({ project })).toThrow(/in an effect scope/);
  });

  it("works inside an effect scope", () => {
    const project = { proxyPath: "/__nextgen", projectId: "proj-1" };
    const scope = effectScope();

    expect(() => scope.run(() => useUser({ project }))).not.toThrow();
    scope.stop();
  });
});
