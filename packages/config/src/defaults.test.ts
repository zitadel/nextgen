import { PublishSchemaBody } from "@zitadel/api/generated/endpoints/zitadelNextGen.zod";
import { describe, expect, it } from "vitest";

import {
  defaultHumanUserSchemaUrl,
  SETUP_USE_CASES,
  getDefaultHumanUserSchema,
  getDefaultHumanUserSchemaBody,
} from "./defaults";

describe("default config rendering", () => {
  it("trims the schema base when rendering the default user schema URL", () => {
    expect(defaultHumanUserSchemaUrl("https://example.test/api/schemas///")).toBe(
      "https://example.test/api/schemas/default-human-user.json",
    );
  });

  it("substitutes the builtin base", () => {
    const schema = getDefaultHumanUserSchema({
      builtinSchemaBase: "https://example.test/api/schemas/",
    });

    expect(schema).toMatchObject({
      title: "DefaultHumanUserSchema",
      metaSchema: "https://example.test/api/schemas/user-schema.json",
      $id: "https://example.test/api/schemas/default-human-user.json",
      objectType: "human-user",
    });
  });

  it("leaves the template's $id out of the schema's create body", () => {
    const body = getDefaultHumanUserSchemaBody();

    expect(body).not.toHaveProperty("$id");
  });

  it("keeps the rest of the template in the schema's create body", () => {
    const { $id: _templateId, ...template } = getDefaultHumanUserSchema();
    void _templateId;

    expect(getDefaultHumanUserSchemaBody()).toEqual(template);
  });

  it.each([...SETUP_USE_CASES])(
    "renders the %s schema as a user schema document the create body takes",
    (useCase) => {
      const schema = getDefaultHumanUserSchema({ useCase });

      expect(PublishSchemaBody.safeParse(schema).success).toBe(true);
      expect(schema).toMatchObject({ kind: "user-schema", $id: expect.any(String) });
    },
  );
});
