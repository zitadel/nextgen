/**
 * The package entry a consumer resolves, rendered on a Node server.
 *
 * Every other spec imports the components from source, which skips the `exports` map entirely,
 * and the edge spec resolves that map under the edge runtime's own conditions. Neither proves
 * that `node` resolution of the published entry works, so this suite imports the package by its
 * name and renders what Node hands back.
 */
import { widgetNames, widgetTags } from "@zitadel/sdk-core/types";
import { describe, expect, it } from "vitest";
import { createSSRApp, h } from "vue";
import { renderToString } from "vue/server-renderer";

describe("the package entry on a Node server", () => {
  it.each(widgetNames)(
    "renders the %s widget from the entry a consumer resolves",
    async (widget) => {
      const sdk = await import("@zitadel/sdk-vue");
      const component = {
        login: sdk.ZitadelLogin,
        logout: sdk.ZitadelLogout,
        session: sdk.ZitadelSession,
      }[widget];
      const html = await renderToString(
        createSSRApp({ render: () => h(component, { projectId: "p1", proxyPath: "/px" }) }),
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
