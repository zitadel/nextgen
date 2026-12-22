import type { Handle, RemixNode } from "remix/component";
import { css } from "remix/component";

import { Document } from "./document.tsx";

export function Page(handle: Handle<{ title: string; children?: RemixNode }>) {
  return () => (
    <Document title={handle.props.title}>
      <main
        mix={css({
          position: "fixed",
          inset: 0,
          overflow: "auto",
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          padding: "48px",
          boxSizing: "border-box",
        })}
      >
        {handle.props.children}
      </main>
    </Document>
  );
}
