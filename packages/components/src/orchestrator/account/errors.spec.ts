import { ApiError } from "@zitadel/api/runtime/fetch";
import { describe, expect, it } from "vitest";

import { errorDetails } from "./errors.js";

describe("errorDetails", () => {
  it("reads the context the server nests as details.details", () => {
    const error = new ApiError(
      400,
      "https://api.test.invalid",
      {
        details: { details: { fields: ["attributes.givenName"] } },
      },
      "refused",
    );

    expect(errorDetails(error)).toEqual({ fields: ["attributes.givenName"] });
  });

  it("answers an empty object when the server sent no context", () => {
    const error = new ApiError(400, "https://api.test.invalid", { message: "refused" }, "refused");

    expect(errorDetails(error)).toEqual({});
  });

  it("answers an empty object when the context is not an object", () => {
    const error = new ApiError(
      400,
      "https://api.test.invalid",
      {
        details: { details: "refused" },
      },
      "refused",
    );

    expect(errorDetails(error)).toEqual({});
  });

  it("answers an empty object for an error that is not an API error", () => {
    expect(errorDetails(new Error("offline"))).toEqual({});
  });
});
