import { Component } from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { render } from "@testing-library/angular";
import { applySession } from "@zitadel/api-mock";
import { _resetConfigForTesting, configureZitadel, type ZitadelProject } from "@zitadel/api/config";
import {
  describeHookCases,
  type HookGlue,
  type HookView,
} from "@zitadel/client-sdk-contract/hooks";
import { _resetSessionStoresForTesting } from "@zitadel/sdk-core/session";

import { injectSession, injectUser } from "../../public-api";

let configured: ZitadelProject | undefined;

@Component({
  selector: "test-session-probe",
  template: `<span data-testid="status">{{ result.status() }}</span
    ><span data-testid="name">{{ result.session()?.display ?? "" }}</span>`,
})
class SessionProbe {
  protected readonly result = injectSession(configured ? { project: configured } : {});
}

@Component({
  selector: "test-user-probe",
  template: `<span data-testid="status">{{ result.status() }}</span
    ><span data-testid="name">{{ result.user()?.display ?? "" }}</span>`,
})
class UserProbe {
  protected readonly result = injectUser(configured ? { project: configured } : {});
}

const glue: HookGlue = {
  kinds: ["session", "user"],
  reset() {
    configured = undefined;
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
    configured = options.withoutProject ? undefined : configureZitadel({ projectId: "proj-1" });
    const { fixture } = await render(Probe);
    const text = (id: string): string | null => {
      fixture.detectChanges();
      return fixture.nativeElement.querySelector(`[data-testid="${id}"]`)?.textContent ?? null;
    };
    return {
      status: () => text("status"),
      name: () => text("name"),
      unmount: () => {
        fixture.destroy();
        TestBed.resetTestingModule();
      },
    };
  },
};

describeHookCases(glue);
