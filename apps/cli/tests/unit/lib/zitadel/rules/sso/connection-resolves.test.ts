import { describe, expect, it } from "vitest";
import { UnparsedFile, ZitadelConfig } from "@/lib/zitadel";
import { SSO_RULES } from "@/lib/zitadel/rules/sso";
import { aConfig, anOidcConnection, configFiles } from "@tests/helpers/config";
import { aSchemaListing } from "@tests/helpers/schemas";
import {
  SCHEMA_FILE,
  SCHEMA_PATH,
  CONNECTION_FILE,
  CONNECTION_PATH,
} from "@tests/helpers/sso-rules";

describe("sso/connection-resolves", () => {
  it("refuse a schema that lists a provider with no connection file, naming the schema", () => {
    const config = aConfig({ schemas: { [SCHEMA_FILE]: aSchemaListing(["acme"]) } });

    const issues = SSO_RULES.flatMap((rule) => {
      return rule.check(config, {});
    });

    expect(issues).toEqual([
      {
        severity: "error",
        rule: "sso/connection-resolves",
        file: SCHEMA_PATH,
        slug: "acme",
        message:
          'sso.providers lists "acme" but there is no connection file with that slug under .zitadel/connections/. Add the file, or remove "acme" from sso.providers.',
      },
    ]);
  });

  it("leave a slug held by a connection file its contract refuses to that file's own findings", () => {
    const config = aConfig({
      schemas: { [SCHEMA_FILE]: aSchemaListing(["acme"]) },
      connections: { [CONNECTION_FILE]: anOidcConnection({ display_name: undefined }) },
    });

    const issues = SSO_RULES.flatMap((rule) => {
      return rule.check(config, {});
    });

    expect(
      config.broken.map((file) => {
        return file.path;
      }),
    ).toEqual([CONNECTION_PATH]);
    expect(
      issues.filter((issue) => {
        return issue.rule === "sso/connection-resolves";
      }),
    ).toEqual([]);
  });

  it("leave a slug named by a connection file that cannot be parsed to that file's own findings", () => {
    const config = ZitadelConfig.of({
      ...configFiles({ schemas: { [SCHEMA_FILE]: aSchemaListing(["acme"]) } }),
      connections: [UnparsedFile.invalidJson(CONNECTION_PATH, "{ not json")],
    });

    const issues = SSO_RULES.flatMap((rule) => {
      return rule.check(config, {});
    });

    expect(
      config.broken.map((file) => {
        return file.path;
      }),
    ).toEqual([CONNECTION_PATH]);
    expect(
      issues.filter((issue) => {
        return issue.rule === "sso/connection-resolves";
      }),
    ).toEqual([]);
  });

  it("leave a slug named by a broken connection file with no slug to that file's own findings", () => {
    const config = aConfig({
      schemas: { [SCHEMA_FILE]: aSchemaListing(["acme"]) },
      connections: { [CONNECTION_FILE]: anOidcConnection({ slug: undefined }) },
    });

    const issues = SSO_RULES.flatMap((rule) => {
      return rule.check(config, {});
    });

    expect(
      config.broken.map((file) => {
        return file.path;
      }),
    ).toEqual([CONNECTION_PATH]);
    expect(
      issues.filter((issue) => {
        return issue.rule === "sso/connection-resolves";
      }),
    ).toEqual([]);
  });
});
