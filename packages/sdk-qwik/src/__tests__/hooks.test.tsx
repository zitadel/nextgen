import { it } from "@zitadel/api-mock/vitest-browser";
import { render } from "@qwik.dev/core";
import { applySession } from "@zitadel/api-mock";
import {
  describeHookCases,
  type HookGlue,
  type HookView,
} from "@zitadel/client-sdk-contract/hooks";

import { SessionProbe, UserProbe } from "./hooks-harness";

let projectId = "proj-1";

const glue: HookGlue = {
  kinds: ["session", "user"],
  reset() {
    projectId = `proj-${crypto.randomUUID()}`;
    document.body.replaceChildren();
  },
  signIn() {
    applySession({
      project_id: projectId,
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
    const project = options.withoutProject
      ? undefined
      : { proxyPath: "/__nextgen", projectId: projectId };
    const host = document.createElement("div");
    document.body.appendChild(host);
    const rendered = await render(host, <Probe project={project} />);
    const text = (id: string): string | null => {
      return host.querySelector(`[data-testid="${id}"]`)?.textContent ?? null;
    };
    return {
      status: () => text("status"),
      name: () => text("name"),
      unmount: () => rendered.cleanup(),
    };
  },
};

describeHookCases(glue, it);
