import { describe, expect, it } from "vitest";

import {
  BrokenFilesError,
  CONFIG_DIRECTORIES,
  ConflictError,
  ConnectionExistsError,
  FileExistsError,
  NoSignInLeftError,
} from "@/lib/zitadel";
import { googleSelection } from "@tests/helpers/idp-values";

/**
 * The schema an edit leaves with no way to sign in.
 */
const SCHEMA_PATH = `${CONFIG_DIRECTORIES.schemas}/customers.json`;

/**
 * The Google connection's file.
 */
const GOOGLE_PATH = `${CONFIG_DIRECTORIES.connections}/google.json`;

/**
 * What a schema left with no way to sign in is refused with.
 */
const NO_SIGN_IN_LEFT = {
  path: SCHEMA_PATH,
  schema: "customers",
  disabling: "password",
  usable: ["password"],
  alternatives: ["passkey"],
};

describe("NoSignInLeftError", () => {
  it("names the schema that would have no way to sign in", () => {
    const error = new NoSignInLeftError(NO_SIGN_IN_LEFT);

    expect(error.message).toBe(`${SCHEMA_PATH} would have no way to sign in left`);
  });

  it("names the schema, what it enabled and its alternatives in its details", () => {
    const error = new NoSignInLeftError(NO_SIGN_IN_LEFT);

    expect(error.details).toEqual({
      file: SCHEMA_PATH,
      usable: ["password"],
      alternatives: ["passkey"],
    });
  });
});

describe("BrokenFilesError", () => {
  it("counts a file once however many problems it has", () => {
    const error = new BrokenFilesError([
      { path: ".zitadel/connections/acme.json", problem: "protocol is missing" },
      { path: ".zitadel/connections/acme.json", problem: "name is missing" },
    ]);

    expect(error.message.split("\n")[0]).toBe("1 configuration file is not valid:");
  });

  it("counts each file that has a problem", () => {
    const error = new BrokenFilesError([
      { path: ".zitadel/connections/acme.json", problem: "protocol is missing" },
      { path: ".zitadel/connections/other.json", problem: "protocol is missing" },
    ]);

    expect(error.message.split("\n")[0]).toBe("2 configuration files are not valid:");
  });

  it("lists every problem, one to a line", () => {
    const error = new BrokenFilesError([
      { path: ".zitadel/connections/acme.json", problem: "protocol is missing" },
      { path: ".zitadel/connections/acme.json", problem: "name is missing" },
    ]);

    expect(error.message.split("\n").slice(1)).toEqual([
      "  - .zitadel/connections/acme.json: protocol is missing",
      "  - .zitadel/connections/acme.json: name is missing",
    ]);
  });
});

describe("ConnectionExistsError", () => {
  it("is a conflict", () => {
    const error = new ConnectionExistsError(GOOGLE_PATH, googleSelection);

    expect(error).toBeInstanceOf(ConflictError);
  });

  it("says the connection file is already there", () => {
    const error = new ConnectionExistsError(GOOGLE_PATH, googleSelection);

    expect(error.message).toBe(`${GOOGLE_PATH} already exists`);
  });

  it("never offers to replace the file", () => {
    const error = new ConnectionExistsError(GOOGLE_PATH, googleSelection);

    expect(error.reason).toBe("connection-exists");
  });

  it("names the file in its details", () => {
    const error = new ConnectionExistsError(GOOGLE_PATH, googleSelection);

    expect(error.details).toEqual({ file: GOOGLE_PATH });
  });

  it("keeps the provider as it was chosen", () => {
    const error = new ConnectionExistsError(GOOGLE_PATH, googleSelection);

    expect(error.selection).toBe(googleSelection);
  });
});

describe("FileExistsError", () => {
  it("is a conflict", () => {
    const error = new FileExistsError(GOOGLE_PATH);

    expect(error).toBeInstanceOf(ConflictError);
  });

  it("states the file-exists reason", () => {
    const error = new FileExistsError(GOOGLE_PATH);

    expect(error.reason).toBe("file-exists");
  });

  it("names the file in its details", () => {
    const error = new FileExistsError(GOOGLE_PATH);

    expect(error.details).toEqual({ file: GOOGLE_PATH });
  });
});
