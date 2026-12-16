import { Component, inject } from "@angular/core";

import { ZitadelSessionService } from "../../../lib/zitadel-session.service";

import { injectSession } from "../../../lib/hooks/inject-session";
import { injectUser } from "../../../lib/hooks/inject-user";
import type { ZitadelSessionResult, ZitadelUserResult } from "../../../lib/hooks/types";

@Component({
  selector: "bind-harness",
  template: `<span>{{ session.status() }}</span>`,
})
export class BindHarness {
  protected readonly session: ZitadelSessionResult = injectSession();
}

@Component({
  selector: "user-bind-harness",
  template: `<span>{{ user.status() }}</span>`,
})
export class UserBindHarness {
  protected readonly user: ZitadelUserResult = injectUser();
}

@Component({
  selector: "service-harness",
  template: `<span>{{ session.status() }}</span>`,
})
export class ServiceHarness {
  protected readonly session = inject(ZitadelSessionService);
}

@Component({
  selector: "service-switch-harness",
  template: `@switch (session.status()) {
    @case ("loading") {
      <span>loading</span>
    }
    @case ("authenticated") {
      <a href="/profile">Profile</a>
    }
    @case ("unauthenticated") {
      <a href="/login">Sign in</a>
    }
  }`,
})
export class ServiceSwitchHarness {
  protected readonly session = inject(ZitadelSessionService);
}
