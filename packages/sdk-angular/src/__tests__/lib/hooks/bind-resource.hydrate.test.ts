import { it } from "@zitadel/api-mock/vitest-browser";
import { applySession } from "@zitadel/api-mock";
import { Component } from "@angular/core";
import { bootstrapApplication, provideClientHydration } from "@angular/platform-browser";
import { waitFor } from "@testing-library/angular";
import { configureZitadel } from "@zitadel/sdk-core/config";
import { sessionStore } from "@zitadel/sdk-core/session";
import { commands } from "vitest/browser";
import { afterEach, describe, expect } from "vitest";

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
});
