import { it as mockIt } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import {
  describeSessionComponents,
  SIGNED_IN_CONTENT,
  SIGNED_OUT_CONTENT,
} from "@zitadel/client-sdk-contract/session-components";
import { Component } from "@angular/core";
import { TestBed } from "@angular/core/testing";
import { render } from "@testing-library/angular";

import { ZitadelSignedIn, ZitadelSignedOut } from "../../public-api";

configureZitadel({ projectId: "session-components", proxyPath: "/__nextgen" });

@Component({
  selector: "test-session-components",
  imports: [ZitadelSignedIn, ZitadelSignedOut],
  template: `<span *zitadelSignedIn>{{ signedIn }}</span
    ><span *zitadelSignedOut>{{ signedOut }}</span>`,
})
class Page {
  protected readonly signedIn = SIGNED_IN_CONTENT;
  protected readonly signedOut = SIGNED_OUT_CONTENT;
}

/**
 * `it` that tears down the components a test rendered once it ends, so no test sees another's.
 */
const it = mockIt.extend<{ resetTestBed: undefined }>({
  resetTestBed: [
    // biome-ignore lint/correctness/noEmptyPattern: Vitest fixture signature requires the destructuring pattern
    async ({}, use) => {
      await use(undefined);
      TestBed.resetTestingModule();
    },
    { auto: true },
  ],
});

describeSessionComponents({
  it,
  applySession,
  store: sessionStore,
  mount: async () => {
    const { fixture } = await render(Page);
    return {
      text: () => {
        fixture.detectChanges();
        return fixture.nativeElement.textContent?.trim() ?? "";
      },
      unmount: () => {
        fixture.destroy();
      },
    };
  },
});
