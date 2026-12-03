import { Banner } from "fumadocs-ui/components/banner";
import { DocsLayout } from "fumadocs-ui/layouts/spacious";

import { Sidebar, SidebarDrawer, SidebarProvider } from "@/components/sidebar";
import { baseOptions } from "@/lib/layout.shared";
import { v4DocsUrl } from "@/lib/shared";
import { source } from "@/lib/source";

export default function Layout({ children }: Pick<LayoutProps<"/docs">, "children">) {
  return (
    <>
      {/* The way to v4's docs, for a v4 customer who lands here. No
          \`id\`: a dismissible banner adds an inline script, which the
          enforced policy would have to hash on every page (csp-adapter.mjs). */}
      <Banner className="text-sm">
        <span>
          Running Zitadel v4?{" "}
          <a href={v4DocsUrl} className="font-medium underline underline-offset-4">
            Go to the v4 docs
          </a>
        </span>
      </Banner>
      <DocsLayout
        tree={source.getPageTree()}
        // A section steps down in the sidebar (components/sidebar.tsx) in place of
        // Fumadocs' menu of root folders.
        tabs={false}
        slots={{ sidebar: { provider: SidebarProvider, main: Sidebar, drawer: SidebarDrawer } }}
        {...baseOptions()}
      >
        {children}
      </DocsLayout>
    </>
  );
}
