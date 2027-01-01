import type { ZitadelWidgetName } from "@zitadel/sdk-core/types";

import { widgetNames, widgetTags } from "@zitadel/sdk-core/types";

import { describe, expect, it } from "vitest";

/**
 * Loads the built package, as a consumer's bundler resolves it, inside the
 * `edge-runtime` VM (the `edge` project in `vitest.config.ts`), which has no
 * `HTMLElement`, `document` or `customElements`, with dependencies resolved the
 * way a bundler resolves them for the edge.
 *
 * The DOM is read when the spec file has loaded the entry, before any test runs:
 * a framework's server renderer, such as Angular's, installs DOM globals of its
 * own once it renders, so a read inside a test would depend on whether a render
 * ran first.
 */
export function describeEdgeEntry(businessLocales: object): void {
  const loaded = {
    HTMLElement: typeof HTMLElement,
    document: typeof document,
    customElements: typeof customElements,
  };
  describe("the SDK entry in the edge runtime", () => {
    it("runs without a DOM", () => {
      expect(loaded).toEqual({
        HTMLElement: "undefined",
        document: "undefined",
        customElements: "undefined",
      });
    });

    it("keeps the locale data it re-exports", () => {
      expect(businessLocales).toHaveProperty("en");
    });
  });
}

/**
 * Renders `widget` with `props` through the SDK's built component, the way its
 * framework renders on a server, and returns the markup.
 */
export type EdgeRender = (
  widget: ZitadelWidgetName,
  props: Readonly<Record<string, string>>,
) => Promise<string>;

/** Renders each widget through the built package inside the `edge-runtime` VM. */
export function describeEdgeRender(render: EdgeRender): void {
  describe("the SDK in the edge runtime", () => {
    it.each(widgetNames)(
      "renders the %s widget as its custom element with its attributes",
      async (widget) => {
        const html = await render(widget, { projectId: "p1", proxyPath: "/px" });
        expect(html).toContain(`<${widgetTags[widget]} `);
        expect(html).toContain('project-id="p1"');
        expect(html).toContain('proxy-path="/px"');
      },
    );

    it("writes the purpose and the resumed sign-in into the login markup", async () => {
      const html = await render("login", {
        projectId: "p1",
        proxyPath: "/px",
        purpose: "register",
        resumeAttemptId: "att_123",
      });
      expect(html).toContain('purpose="register"');
      expect(html).toContain('resume-attempt-id="att_123"');
    });

    it("omits the language when none is set", async () => {
      const html = await render("login", { projectId: "p1", proxyPath: "/px" });
      expect(html).not.toContain("lang=");
    });
  });
}
