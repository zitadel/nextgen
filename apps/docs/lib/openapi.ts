import type { OpenAPIV3_2 } from "fumadocs-openapi";
import { createOpenAPI } from "fumadocs-openapi/server";

// The server's API, shaped from the committed OpenAPI embed by
// scripts/bundle-openapi.mjs and imported as a module, so it ships inside the
// build.
import openapiDocument from "../.generated/openapi.mjs";

type Document = typeof openapiDocument;

// A platform twin (`x-zitadel-platform-of`) is a project operation served at
// `/platform/…` for the platform project (ADR 101). It gets no page of its
// own: its project operation's page is its reference, as the clients call
// the twin through the project operation's method. The API reference's index
// says where the twins live; /docs/openapi.json keeps them.
function withoutPlatformTwins(document: Document): Document {
  const paths = Object.fromEntries(
    Object.entries(document.paths ?? {}).flatMap(([path, item]) => {
      const kept = Object.entries(item as Record<string, unknown>).filter(
        ([, operation]) =>
          typeof operation !== "object" ||
          operation === null ||
          !("x-zitadel-platform-of" in operation),
      );
      const operations = kept.filter(([, value]) => typeof value === "object" && value !== null);
      return operations.some(([, value]) => "operationId" in (value as object))
        ? [[path, Object.fromEntries(kept)]]
        : [];
    }),
  );
  return { ...document, paths } as Document;
}

// note: this is a server-side API
export const openapi = createOpenAPI({
  input: {
    // fumadocs-openapi types a document as OpenAPI 3.2 and upgrades an older
    // one as it loads it; this one is 3.1.
    "zitadel-nextgen": withoutPlatformTwins(openapiDocument) as unknown as OpenAPIV3_2.Document,
  },
});
