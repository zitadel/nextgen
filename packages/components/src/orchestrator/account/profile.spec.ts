import { http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";

import type { ZlCheckbox } from "../../atoms/zl-checkbox.js";
import type { ZlField } from "../../atoms/zl-field.js";
import type { ZlSelect } from "../../atoms/zl-select.js";
import { accountTest, found, shows } from "../__tests__/account-fixture.js";

import { profileChanges, profileFields } from "./profile.js";

const SCHEMA = {
  required: ["email"],
  properties: {
    email: { type: "string", format: "email" },
    givenName: { type: "string" },
    age: { type: "integer" },
    newsletter: { type: "boolean" },
    plan: { type: "string", enum: ["free", "pro"] },
    employee_number: { type: "string", readOnly: true, title: "Employee number" },
    tags: { type: "array" },
    secret: { type: "string", writeOnly: true },
    address: { type: "object", properties: { zip: { type: "string" } } },
  },
};

const ATTRIBUTES = {
  email: "alice@acme.com",
  givenName: "Alice",
  age: 40,
  newsletter: true,
  plan: "free",
  employee_number: "E-1",
  tags: ["a"],
  secret: "hidden",
  address: { zip: "8001" },
};

/** What each input holds before anything is typed. */
function untouched(): Map<string, string> {
  return new Map(
    profileFields(SCHEMA, ATTRIBUTES).map((field) => {
      return [field.path, field.value];
    }),
  );
}

describe("profileFields", () => {
  it("picks each input from the property and flattens nested objects", () => {
    expect(
      profileFields(SCHEMA, ATTRIBUTES).map((field) => {
        return [field.path, field.control, field.value];
      }),
    ).toEqual([
      ["email", "email", "alice@acme.com"],
      ["address.zip", "text", "8001"],
      ["age", "number", "40"],
      ["employee_number", "text", "E-1"],
      ["givenName", "text", "Alice"],
      ["newsletter", "checkbox", "true"],
      ["plan", "select", "free"],
      ["tags", "text", '["a"]'],
    ]);
  });

  it("offers no null choice for a nullable enum", () => {
    const [plan] = profileFields(
      { properties: { plan: { type: ["string", "null"], enum: ["free", "pro", null] } } },
      {},
    );

    expect(plan?.options).toEqual(["free", "pro"]);
  });

  it("keeps the numeric and boolean choices of an enum and drops only null", () => {
    const [level] = profileFields(
      { properties: { level: { type: ["integer", "null"], enum: [1, 2, null] } } },
      {},
    );
    const [flag] = profileFields(
      { properties: { flag: { type: "boolean", enum: [true, false] } } },
      {},
    );

    expect(level?.options).toEqual([1, 2]);
    expect(flag?.options).toEqual([true, false]);
  });

  it("lists required fields first and the others by name, whatever order the document has", () => {
    const paths = profileFields(
      {
        properties: {
          zeta: { type: "string" },
          email: { type: "string" },
          alpha: { type: "string" },
          name: { type: "string" },
        },
        required: ["name", "email"],
      },
      {},
    ).map((field) => {
      return field.path;
    });

    expect(paths).toEqual(["name", "email", "alpha", "zeta"]);
  });

  it("makes read-only properties and uneditable types read-only", () => {
    const readOnly = profileFields(SCHEMA, ATTRIBUTES)
      .filter((field) => {
        return field.readOnly;
      })
      .map((field) => {
        return field.path;
      });

    expect(readOnly).toEqual(["employee_number", "tags"]);
  });

  it("labels a field by its title, else by its name", () => {
    const labels = profileFields(SCHEMA, ATTRIBUTES).map((field) => {
      return field.label;
    });

    expect(labels).toContain("Given name");
    expect(labels).toContain("Employee number");
  });
});

describe("profileChanges", () => {
  it("is empty when nothing was edited", () => {
    expect(profileChanges(profileFields(SCHEMA, ATTRIBUTES), untouched())).toEqual({});
  });

  it.each([
    ["a text", "givenName", "Alicia", { givenName: "Alicia" }],
    ["a number", "age", "41", { age: 41 }],
    ["an unticked checkbox", "newsletter", "", { newsletter: false }],
    ["a choice", "plan", "pro", { plan: "pro" }],
    ["an emptied input", "givenName", "", { givenName: null }],
    ["a nested value", "address.zip", "9000", { address: { zip: "9000" } }],
    ["a read-only value", "employee_number", "E-2", {}],
  ])("sends only %s that changed", (_label, path, input, expected) => {
    const inputs = untouched().set(path, input);

    expect(profileChanges(profileFields(SCHEMA, ATTRIBUTES), inputs)).toEqual(expected);
  });
});

/** The reads of the profile section, answering the given attributes. */
function profileReads(attributes: () => Record<string, unknown>) {
  return [
    http.get("*/users/me/schema", () => {
      return HttpResponse.json({ id: "sch_1", schema: SCHEMA, metadata: {} });
    }),
    http.get("*/users/me", () => {
      return HttpResponse.json({
        id: "user_test",
        schema: "sch_1",
        attributes: attributes(),
        metadata: {},
      });
    }),
  ];
}

describe("the profile section", () => {
  accountTest("shows the user's values, read-only ones read-only", async ({ api, mount }) => {
    api.use(...profileReads(() => ATTRIBUTES));

    const element = mount("zitadel-my-details");

    expect((await found<ZlField>(element, '[data-path="givenName"]')).value).toBe("Alice");
    expect((await found<ZlField>(element, '[data-path="employee_number"]')).readOnly).toBe(true);
    expect((await found<ZlCheckbox>(element, '[data-path="newsletter"]')).checked).toBe(true);
  });

  accountTest(
    "words the empty choice of an enum in the visitor's language",
    async ({ api, mount }) => {
      api.use(
        ...profileReads(() => {
          return ATTRIBUTES;
        }),
      );
      const element = mount("zitadel-my-details");
      element.lang = "de";

      await vi.waitFor(async () => {
        expect((await found<ZlSelect>(element, '[data-path="plan"]')).placeholder).toBe(
          "Auswählen…",
        );
      });
    },
  );

  accountTest("saves an edit and says so", async ({ api, mount }) => {
    let stored: Record<string, unknown> = ATTRIBUTES;
    api.use(
      ...profileReads(() => {
        return stored;
      }),
      http.patch("*/users/me", async ({ request }) => {
        const body = (await request.json()) as { attributes: Record<string, unknown> };
        stored = { ...stored, ...body.attributes };
        return HttpResponse.json({
          id: "user_test",
          schema: "sch_1",
          attributes: stored,
          metadata: {},
        });
      }),
    );
    const element = mount("zitadel-my-details");
    (await found<ZlField>(element, '[data-path="givenName"]')).value = "Alicia";

    (await found<HTMLFormElement>(element, "form")).requestSubmit();

    await shows(element, 'section [role="status"]', "Your profile was saved.");
    expect((await found<ZlField>(element, '[data-path="givenName"]')).value).toBe("Alicia");
  });

  accountTest("clears the saved message when the next save is refused", async ({ api, mount }) => {
    api.use(
      ...profileReads(() => {
        return ATTRIBUTES;
      }),
      http.patch("*/users/me", () => {
        return HttpResponse.json({
          id: "user_test",
          schema: "sch_1",
          attributes: ATTRIBUTES,
          metadata: {},
        });
      }),
    );
    const element = mount("zitadel-my-details");
    (await found<ZlField>(element, '[data-path="givenName"]')).value = "Alicia";
    (await found<HTMLFormElement>(element, "form")).requestSubmit();
    await shows(element, 'section [role="status"]', "Your profile was saved.");

    (await found<ZlField>(element, '[data-path="email"]')).value = "";
    (await found<HTMLFormElement>(element, "form")).requestSubmit();

    await expect
      .poll(() => {
        return element.shadowRoot?.querySelector('section [role="status"]')?.textContent ?? "";
      })
      .not.toContain("Your profile was saved.");
  });

  accountTest.for([
    [400, "req.invalid", "Check these fields: Given name.", "This value is not valid."],
    [409, "user.already_exists", "Already in use: Given name.", "This value is already in use."],
  ] as const)(
    "names the fields the server refuses with %s %s",
    async ([status, code, summary, fieldMessage], { api, mount }) => {
      api.use(
        ...profileReads(() => {
          return ATTRIBUTES;
        }),
        http.patch("*/users/me", () => {
          return HttpResponse.json(
            { code, message: "no", details: { details: { fields: ["attributes.givenName"] } } },
            { status },
          );
        }),
      );
      const element = mount("zitadel-my-details");
      const field = await found<ZlField>(element, '[data-path="givenName"]');
      field.value = "x";

      (await found<HTMLFormElement>(element, "form")).requestSubmit();

      await shows(element, 'section [role="alert"]', summary);
      await expect.poll(() => field.error).toBe(fieldMessage);
    },
  );

  accountTest.for([
    [400, "req.invalid", "Some values are not valid."],
    [422, "user.attributes_invalid", "Some values are not valid."],
    [409, "user.already_exists", "One of the values is already in use."],
  ] as const)(
    "words a %s %s refusal that names no field itself",
    async ([status, code, summary], { api, mount }) => {
      api.use(
        ...profileReads(() => {
          return ATTRIBUTES;
        }),
        http.patch("*/users/me", () => {
          return HttpResponse.json({ code, message: "server words" }, { status });
        }),
      );
      const element = mount("zitadel-my-details");
      (await found<ZlField>(element, '[data-path="givenName"]')).value = "x";

      (await found<HTMLFormElement>(element, "form")).requestSubmit();

      await shows(element, 'section [role="alert"]', summary);
    },
  );

  accountTest("offers to try again when the profile cannot be read", async ({ api, mount }) => {
    // The first handler that matches answers, so the failure goes before the working reads.
    api.use(
      http.get("*/users/me", () => {
        return new HttpResponse(null, { status: 500 });
      }),
      ...profileReads(() => {
        return ATTRIBUTES;
      }),
    );

    const element = mount("zitadel-my-details");

    await shows(element, 'section [role="alert"]', "Could not load this section.");
    await found(element, '[part="retry"]');
  });

  accountTest("shows a read-only checkbox as yes or no", async ({ api, mount }) => {
    api.use(
      http.get("*/users/me/schema", () => {
        return HttpResponse.json({
          id: "sch_1",
          schema: { properties: { verified: { type: "boolean", readOnly: true } } },
          metadata: {},
        });
      }),
      ...profileReads(() => {
        return { verified: true };
      }),
    );

    const element = mount("zitadel-my-details");

    expect((await found<ZlField>(element, '[data-path="verified"]')).value).toBe("Yes");
  });
});
