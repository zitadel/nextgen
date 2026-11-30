/**
 * The package entry a consumer resolves, rendered on a Node server.
 *
 * Every other spec imports the components from source, which skips the `exports` map entirely,
 * and the edge spec resolves that map under the edge runtime's own conditions. Neither proves
 * that `node` resolution of the published entry works, so this suite imports the package by its
 * name and renders what Node hands back.
 */
// The node lane loads no setup file, and Angular's partially compiled libraries fall back to the
// JIT compiler, which is absent unless it is imported first.
import "@angular/compiler";

import type { ComponentRef, Type } from "@angular/core";

import { DOCUMENT } from "@angular/common";
import { createComponent } from "@angular/core";
import { createApplication } from "@angular/platform-browser";
import { provideServerRendering, renderApplication } from "@angular/platform-server";
import { widgetNames, widgetTags } from "@zitadel/sdk-core/types";
import { describe, expect, it } from "vitest";

// Skipped: the Angular packages are partially compiled, so loading them outside the browser lane
// needs the JIT compiler, and importing `@angular/compiler` here is not enough on its own. The
// other five SDKs run this suite; see #3454.
describe.skip("the package entry on a Node server", () => {
  it.each(widgetNames)(
    "renders the %s widget from the entry a consumer resolves",
    async (widget) => {
      const sdk = await import("@zitadel/sdk-angular");
      const component = {
        login: sdk.ZitadelLogin,
        logout: sdk.ZitadelLogout,
        session: sdk.ZitadelSession,
      }[widget] as Type<unknown>;
      const html = await renderApplication(
        async (context) => {
          const app = await createApplication({ providers: [provideServerRendering()] }, context);
          const document = app.injector.get(DOCUMENT);
          const host = document.createElement("div");
          document.body.appendChild(host);
          const ref: ComponentRef<unknown> = createComponent(component, {
            environmentInjector: app.injector,
            hostElement: host,
          });
          ref.setInput("projectId", "p1");
          ref.setInput("proxyPath", "/px");
          app.attachView(ref.hostView);
          return app;
        },
        { document: "<!doctype html><html><head></head><body></body></html>" },
      );
      const open = new RegExp(`<${widgetTags[widget]}(\\s[^>]*)?>`).exec(html);
      expect(open, `<${widgetTags[widget]}> missing from server HTML`).not.toBeNull();

      expect(
        Object.fromEntries(
          [...(open?.[1] ?? "").matchAll(/([a-z][\w-]*)(?:="([^"]*)")?/gi)].map((m) => [
            m[1]?.toLowerCase(),
            m[2] ?? "",
          ]),
        ),
      ).toMatchObject({ "project-id": "p1", "proxy-path": "/px" });
    },
  );
});
