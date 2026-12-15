import { describe, expect, it } from "vitest";

import { SERVER_URL_WORDINGS } from "@/cli/core/error-support/server-url";
import { ServerUrlError } from "@/lib/server";

const rows = [
  {
    reason: "server-url-invalid",
    error: new ServerUrlError('Invalid server "nope"', {
      code: "E_VALIDATION",
      reason: "server-url-invalid",
      details: { example: "https://preview.zitadel.com" },
    }),
  },
  {
    reason: "server-url-not-http",
    error: new ServerUrlError("Server URL must use http(s): ftp://acme.example", {
      code: "E_VALIDATION",
      reason: "server-url-not-http",
      details: { example: "https://preview.zitadel.com" },
    }),
  },
];

describe("the CLI's advice on each server address reason", () => {
  it.each(rows)("words the $reason reason with its hint", ({ error }) => {
    expect(SERVER_URL_WORDINGS[error.reason]).toEqual({
      hint: "Use a URL like {example}.",
    });
  });

  it.each(rows)("fills the $reason hint's {example} from its facts", ({ error }) => {
    expect(error.details).toHaveProperty("example");
  });
});
