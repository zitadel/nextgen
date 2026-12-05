import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { Component } from "@angular/core";
import { bootstrapApplication, provideClientHydration } from "@angular/platform-browser";
import { TestBed } from "@angular/core/testing";
import { waitFor } from "@testing-library/angular";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { commands } from "vitest/browser";
import { afterEach, describe, expect, vi } from "vitest";

import { bindResource } from "../../../lib/hooks/bind-resource";
import { BindHarness } from "./bind-harness.component";

const PROJECT_ID = "angular-bind-hydrate";

configureZitadel({ projectId: PROJECT_ID, proxyPath: "/__nextgen" });

const SIGNED_IN = {
  project_id: PROJECT_ID,
  user_id: "user-1",
  user: { user_id: "user-1", identifier: "bob@example.com", display: "Bob" },
};

afterEach(() => {
  document.body.innerHTML = "";
});

describe("bindResource()", () => {
  it("server markup resumes, subscribes, and a refresh after resumption updates the view", async () => {
    applySession(null);
    const html = await commands.renderServer("<bind-harness />");
    document.body.innerHTML = html
      .slice(html.indexOf("<body"), html.indexOf("</body>"))
      .replace(/^<body[^>]*>/, "");
    expect(document.body.textContent).toContain("loading");
    const rendered = document.body.querySelector("bind-harness span");

    @Component({
      selector: "app-root",
      standalone: true,
      imports: [BindHarness],
      template: `<bind-harness />`,
    })
    class Root {}
    applySession(SIGNED_IN);
    const appRef = await bootstrapApplication(Root, {
      providers: [provideClientHydration()],
    });

    await waitFor(() =>
      expect(document.body.querySelector("bind-harness span")?.textContent).toBe("authenticated"),
    );
    expect(document.body.querySelector("bind-harness span")).toBe(rendered);
    applySession(null);
    await sessionStore().refresh();

    await waitFor(() =>
      expect(document.body.querySelector("bind-harness span")?.textContent).toBe("unauthenticated"),
    );
    appRef.destroy();
  });

  it("delivers the loading snapshot first even with a warm cache, so hydration matches the server", async () => {
    applySession(SIGNED_IN);
    const warm = sessionStore();
    const unwarm = warm.subscribe(() => {});
    await warm.refresh();
    const rendered: string[] = [];
    @Component({ template: "{{ show() }}" })
    class Probe {
      readonly bound = bindResource("useThing", sessionStore());
      show(): string {
        rendered.push(this.bound.status());
        return this.bound.status();
      }
    }
    const fixture = TestBed.createComponent(Probe);
    fixture.detectChanges();

    expect(rendered[0]).toBe("loading");
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(fixture.nativeElement.textContent).toContain("authenticated");
    });
    fixture.destroy();
    unwarm();
  });
});
