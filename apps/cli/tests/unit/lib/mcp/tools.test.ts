import { describe, expect, it } from "vitest";
import { z } from "zod";

import { ArgumentError, Tool } from "@/lib/mcp/tools";
import { thrownBy } from "@tests/helpers/thrown-value";

const READS = { writes: false, tags: [] } as const;
const WRITES = { writes: true, tags: [] } as const;

/**
 * The most the read tools may weigh as a client lists them, in characters of
 * JSON: every session carries the list in the agent's context, so growth is a
 * cost someone has to decide on (ADR 091 §3).
 */
const READ_LIST_BUDGET = 60_000;

/** The names of the tools a selection offers. */
const namesOf = (selection: Parameters<typeof Tool.offered>[0]): string[] => {
  return Tool.offered(selection).map((tool) => {
    return tool.name;
  });
};

/** The tool for an operation, among everything that can be offered. */
const toolNamed = (name: string): Tool => {
  const tool = Tool.offered(WRITES).find((candidate) => {
    return candidate.name === name;
  });
  if (tool === undefined) {
    throw new Error(`${name} is not offered`);
  }

  return tool;
};

/** A tool as a client lists it. */
const listed = (tool: Tool) => {
  return {
    name: tool.name,
    title: tool.title,
    description: tool.description,
    inputSchema: tool.inputSchema["~standard"].jsonSchema.input({ target: "draft-2020-12" }),
    annotations: tool.annotations,
  };
};

/** The arguments a tool's listed schema names, and the ones it requires. */
const argumentsOf = (tool: Tool) => {
  const schema = z
    .object({
      properties: z.record(z.string(), z.unknown()),
      required: z.array(z.string()).default([]),
    })
    .parse(listed(tool).inputSchema);

  return { named: Object.keys(schema.properties), required: schema.required };
};

describe("Tool.offered", () => {
  describe("with reads only", () => {
    it.each([
      ["a GET", "getUser"],
      ["a POST the spec marks read-only", "queryUsers"],
      ["a POST that evaluates and changes nothing", "evaluatePolicy"],
    ])("offers %s", (_, name) => {
      expect(namesOf(READS)).toContain(name);
    });

    it.each([
      ["creates", "createUser"],
      ["updates", "updateUser"],
      ["deletes", "deleteUser"],
    ])("offers nothing that %s", (_, name) => {
      expect(namesOf(READS)).not.toContain(name);
    });

    it("stays within the size an agent's context is charged for", () => {
      const size = JSON.stringify(Tool.offered(READS).map(listed)).length;

      expect(size).toBeLessThan(READ_LIST_BUDGET);
    });
  });

  describe("with writes", () => {
    it.each([
      ["reads", "getUser"],
      ["creates", "createUser"],
      ["deletes", "deleteUser"],
    ])("offers what %s", (_, name) => {
      expect(namesOf(WRITES)).toContain(name);
    });

    it.each([
      ["an application's backend calls while a user signs in", "createAuthAttempt"],
      ["returns a client secret", "publishApplication"],
      ["returns a session token", "createSession"],
      ["only an end user's session cookie authenticates", "getMySession"],
      ["reads the flow's cookie", "getFlowStep"],
    ])("never offers an operation that %s", (_, name) => {
      expect(namesOf(WRITES)).not.toContain(name);
    });
  });

  describe("with tags", () => {
    it("narrows to the operations of those tags, in any case", () => {
      const tags = new Set(
        Tool.offered({ writes: false, tags: ["users", "TEAMS"] }).map((tool) => {
          return tool.operation.tag;
        }),
      );

      expect([...tags].sort()).toEqual(["Teams", "Users"]);
    });
  });
});

describe("Tool.tags", () => {
  it("names the parts of the API that have tools, and none that has only application operations", () => {
    const tags = Tool.tags();

    expect(tags).toContain("Users");
    expect(tags).not.toContain("Authentication Attempts");
  });
});

describe("Tool.firstSentence", () => {
  it.each([
    [
      "ends at the first full stop",
      "Returns a user. It never returns a secret.",
      "Returns a user.",
    ],
    ["keeps a code span's full stops", "Reads `a.b.c` first. Then more.", "Reads `a.b.c` first."],
    [
      "passes an abbreviation's full stop",
      "Takes a value, e.g. Five. Then more.",
      "Takes a value, e.g. Five.",
    ],
    ["stops at the first paragraph", "One line\n\nAnother paragraph.", "One line"],
  ])("%s", (_, markdown, sentence) => {
    expect(Tool.firstSentence(markdown)).toBe(sentence);
  });
});

describe("a tool", () => {
  it("is named by its operationId and described by its summary, method and path", () => {
    const tool = toolNamed("getUser");

    expect([tool.name, tool.description]).toEqual([
      "getUser",
      `${tool.operation.summary}: GET /users/{user_id}.`,
    ]);
  });

  it("says that a destructive operation asks the user first", () => {
    expect(toolNamed("deleteUser").description).toContain("the user is asked to confirm");
  });

  it("says how to follow a paged operation's cursor", () => {
    expect(toolNamed("queryUsers").description).toContain("next_page_token");
  });

  it.each([
    ["a read as changing nothing", "queryUsers", { readOnlyHint: true, openWorldHint: false }],
    [
      "a delete as destructive and safe to repeat",
      "deleteUser",
      { readOnlyHint: false, destructiveHint: true, idempotentHint: true, openWorldHint: false },
    ],
    [
      "a create as neither",
      "createUser",
      { readOnlyHint: false, destructiveHint: false, idempotentHint: false, openWorldHint: false },
    ],
  ])("hints %s", (_, name, hints) => {
    const tool = toolNamed(name);

    expect(tool.annotations).toEqual({ title: tool.operation.summary, ...hints });
  });

  it("takes its path parameters by name and its body as body", () => {
    expect(argumentsOf(toolNamed("updateUser"))).toEqual({
      named: ["user_id", "body"],
      required: ["user_id"],
    });
  });

  it("requires no project_id, since the session has a project", () => {
    expect(argumentsOf(toolNamed("listEvents")).required).toEqual([]);
  });

  it("lists each field's description cut to its first sentence", () => {
    const descriptions = JSON.stringify(listed(toolNamed("queryUsers")).inputSchema).match(
      /"description":"[^"]*"/g,
    );

    expect(
      (descriptions ?? []).filter((description) => {
        return /[.!?] [A-Z]/.test(description);
      }),
    ).toEqual([]);
  });
});

describe("Tool.request", () => {
  it("sends an empty body where one is required and none was given", () => {
    const request = toolNamed("queryUsers").request({}, "proj_1");

    expect({ path: request.path, query: request.query, body: request.body }).toEqual({
      path: "/users/query",
      query: [],
      body: {},
    });
  });

  it("fills a required project_id the call leaves out, and repeats a list's name in the query", () => {
    const request = toolNamed("listEvents").request({ category: ["auth", "session"] }, "proj_1");

    expect(request.query).toEqual([
      ["project_id", "proj_1"],
      ["category", "auth"],
      ["category", "session"],
    ]);
  });

  it("percent-encodes a path parameter", () => {
    const request = toolNamed("getVariable").request({ variable_name: "A/B" }, "proj_1");

    expect(request.path).toBe("/variables/A%2FB");
  });

  it.each([
    ["an empty value", ""],
    ["a dot path", ".."],
    ["a control character", "user\u0007"],
  ])("refuses %s for a path parameter", (_, value) => {
    const tool = toolNamed("getUser");

    const refusal = thrownBy(() => {
      return tool.request({ user_id: value }, "proj_1");
    });

    expect(refusal).toBeInstanceOf(ArgumentError);
  });
});
