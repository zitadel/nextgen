import type { Handle, RemixNode } from "remix/component";

import { Document } from "./document.tsx";

export function Page(handle: Handle<{ title: string; children?: RemixNode }>) {
  return () => (
    <Document title={handle.props.title}>
      <main>{handle.props.children}</main>
    </Document>
  );
}
