import { cleanup, render } from "@solidjs/testing-library";
import { _resetConfigForTesting, configureZitadel, type ZitadelProject } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import {
  describeHookCases,
  type HookGlue,
  type HookView,
} from "@zitadel/client-sdk-contract/hooks";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";

import { createSession, createUser } from "../index";

function SessionProbe(props: { project?: ZitadelProject }) {
  const result = createSession(props.project ? { project: props.project } : {});
  return (
    <>
      <span data-testid="status">{result.status}</span>
      <span data-testid="name">{result.session?.display ?? ""}</span>
    </>
  );
}

function UserProbe(props: { project?: ZitadelProject }) {
  const result = createUser(props.project ? { project: props.project } : {});
  return (
    <>
      <span data-testid="status">{result.status}</span>
      <span data-testid="name">{result.user?.display ?? ""}</span>
    </>
  );
}

const glue: HookGlue = {
  kinds: ["session", "user"],
  reset() {
    cleanup();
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
    let Probe: typeof SessionProbe | typeof UserProbe;
    switch (kind) {
      case "session": {
        Probe = SessionProbe;
        break;
      }
      case "user": {
        Probe = UserProbe;
        break;
      }
      default: {
        throw new Error(`No glue mounts the hook of the "${kind}" kind.`);
      }
    }
    const project = options.withoutProject ? undefined : configureZitadel({ projectId: "proj-1" });
    const { container, unmount } = render(() => <Probe project={project} />);
    const text = (id: string): string | null => {
      return container.querySelector(`[data-testid="${id}"]`)?.textContent ?? null;
    };
    return {
      status: () => text("status"),
      name: () => text("name"),
      unmount,
    };
  },
};

describeHookCases(glue);
