import type { StandardSchemaWithJSON, ToolAnnotations } from "@modelcontextprotocol/server";
import { z } from "zod";

import { type ApiRequest, Operation } from "@/lib/backend";
import * as schemas from "@/lib/backend/schemas";

/** Which operations become tools. */
export type ToolSelection = Readonly<{
  /** Offer the operations that create, change or delete, beside the ones that only read. */
  writes: boolean;
  /** Only the operations of these tags (`Users`, `Teams`), in any case; every tag when empty. */
  tags: readonly string[];
}>;

/** Why a call's arguments cannot become a request, worded for the agent that made it. */
export class ArgumentError extends Error {}

/** What stands in for a `project_id` a call leaves out. */
const PROJECT_DEFAULT = "Defaults to the project of the directory the server was started in.";

/** What a paging tool says about its cursor. */
const PAGING_NOTE =
  "A page ends with next_page_token when there are more; pass it back as page_token.";

/** What a destructive tool says about the confirmation it needs. */
const CONFIRMATION_NOTE =
  "It deletes, revokes or rolls back, so the user is asked to confirm before it is sent.";

/**
 * Where a description's first sentence ends, as the docs read it
 * (`apps/docs/lib/description.ts`): at a full stop, question or exclamation
 * mark, and any closing quote or bracket, followed by a space and something
 * other than a lower-case letter.
 */
const SENTENCE_END =
  /(?<!\b(?:[Ee]\.g|[Ii]\.e|[Cc]f|[Vv]s|[Aa]pprox|[Ii]ncl))[.!?]["'’”)\]]*(?= +[^a-z ])/;

/** A path value that would change which path the request names. */
const UNSAFE_PATH_VALUE = /^\.{0,2}$|[\p{Cc}]/u;

/**
 * One operation of the Zitadel API as an MCP tool: named by its `operationId`
 * and typed by the schemas the spec generates, the ones the `api` command
 * types its fields with.
 *
 * An operation is offered when the CLI can call it with the project secret
 * and an operator has a use for it. One an application's backend calls while
 * a user signs in is not, and neither is one whose response carries a
 * credential, which must not enter a model's context.
 */
export class Tool {
  /** The operation the tool calls. */
  readonly operation: Operation;

  /** The schema of the tool's arguments: the path and query parameters by name, the JSON body as `body`. */
  readonly inputSchema: StandardSchemaWithJSON;

  /**
   * @param operation - The operation the tool calls.
   */
  private constructor(operation: Operation) {
    this.operation = operation;
    this.inputSchema = Tool.withShortDescriptions(Tool.inputOf(operation));
  }

  /**
   * The tools a selection offers, in the spec's order.
   *
   * @param selection - Whether to offer writes, and the tags to narrow to.
   * @returns The tools.
   */
  static offered({ writes, tags }: ToolSelection): readonly Tool[] {
    const wanted = new Set(
      tags.map((tag) => {
        return tag.toLowerCase();
      }),
    );

    return Operation.all()
      .filter((operation) => {
        return (
          Tool.offers(operation) &&
          (writes || operation.readOnly) &&
          (wanted.size === 0 || wanted.has(operation.tag.toLowerCase()))
        );
      })
      .map((operation) => {
        return new Tool(operation);
      });
  }

  /**
   * The tags of the operations that can be tools, in the spec's order.
   *
   * @returns The tags.
   */
  static tags(): readonly string[] {
    return [
      ...new Set(
        Operation.all()
          .filter((operation) => {
            return Tool.offers(operation);
          })
          .map((operation) => {
            return operation.tag;
          }),
      ),
    ];
  }

  /**
   * The first sentence of a Markdown description's first paragraph. A code
   * span's or a link's full stops end nothing, so they are masked first.
   *
   * @param markdown - The description.
   * @returns Its first sentence.
   */
  static firstSentence(markdown: string): string {
    const paragraph = (markdown.trim().split(/\n\s*\n/)[0] ?? "").replace(/\s+/g, " ").trim();
    const masked = paragraph.replace(/`[^`]*`|\[[^\]]*\]\([^)]*\)/g, (span) => {
      return span.replace(/[.!?]/g, "X");
    });
    const end = SENTENCE_END.exec(masked);

    return end === null ? paragraph : paragraph.slice(0, end.index + end[0].length);
  }

  /** The `operationId`, as the API reference and the `api` command name it. */
  get name(): string {
    return this.operation.id;
  }

  /** What the tool does, in the spec's words. */
  get title(): string {
    return this.operation.summary;
  }

  /** What an agent reads before choosing the tool. */
  get description(): string {
    const { operation } = this;

    return [
      `${operation.summary}: ${operation.method} ${operation.path}.`,
      ...(operation.paging === null ? [] : [PAGING_NOTE]),
      ...(operation.destructive ? [CONFIRMATION_NOTE] : []),
    ].join(" ");
  }

  /**
   * MCP's hints for a client deciding whether to ask before a call: a read
   * changes nothing, the spec says which writes destroy, a `PUT` or `DELETE`
   * may be sent twice, and nothing here reaches beyond the one server.
   */
  get annotations(): ToolAnnotations {
    const { operation } = this;
    if (operation.readOnly) {
      return {
        title: operation.summary,
        readOnlyHint: true,
        openWorldHint: false,
      };
    }

    return {
      title: operation.summary,
      readOnlyHint: false,
      destructiveHint: operation.destructive,
      idempotentHint: operation.method === "PUT" || operation.method === "DELETE",
      openWorldHint: false,
    };
  }

  /**
   * The request a call makes: the path filled in, the query parameters it was
   * given (a list repeats its name), and the body. A `project_id` the
   * operation needs and the call leaves out is the server's project, and a
   * required body left out is `{}`, both as on the `api` command.
   *
   * @param args - The call's arguments, already checked against {@link inputSchema}.
   * @param projectId - The project the server was started for.
   * @returns The request, ready to send.
   * @throws {ArgumentError} When a path parameter's value would name another path.
   */
  request(args: Readonly<Record<string, unknown>>, projectId: string): ApiRequest {
    const { operation } = this;
    const path = operation.path.replace(/\{([^}]+)\}/g, (_, name: string) => {
      const value = String(args[name] ?? (name === "project_id" ? projectId : ""));
      if (UNSAFE_PATH_VALUE.test(value)) {
        throw new ArgumentError(
          `${name} must be an id, and ${JSON.stringify(value)} is empty, a dot path or holds a control character`,
        );
      }

      return encodeURIComponent(value);
    });
    const query = operation.parameters
      .filter((parameter) => {
        return parameter.in === "query";
      })
      .flatMap((parameter) => {
        const value =
          args[parameter.name] ??
          (parameter.name === "project_id" && parameter.required ? projectId : undefined);
        if (value === undefined || value === null) {
          return [];
        }

        return (Array.isArray(value) ? value : [value]).map((item) => {
          return [parameter.name, String(item)] as const;
        });
      });
    const body = args.body ?? (operation.body === "required" ? {} : undefined);

    return {
      operation,
      path,
      query,
      ...(body === undefined ? {} : { body }),
    };
  }

  /**
   * Whether an operation can be a tool at all, whatever the selection: the
   * CLI can call it, an operator has a use for it, and its response holds no
   * credential.
   *
   * @param operation - The operation.
   * @returns Whether it can be offered.
   */
  private static offers(operation: Operation): boolean {
    return (
      operation.uncallable === undefined && operation.plane !== "app" && !operation.returnsSecret
    );
  }

  /**
   * The generated Zod schema for one part of an operation's request:
   * `GetUserParams`, `ListEventsQueryParams`, `QueryUsersBody`. orval names
   * them after the `operationId` with its first letter raised.
   *
   * @param operation - The operation.
   * @param part - Which part of its request.
   * @returns The schema, or undefined when none was generated.
   */
  private static schemaOf(
    operation: Operation,
    part: "Params" | "QueryParams" | "Body",
  ): z.ZodType | undefined {
    const name = `${operation.id.charAt(0).toUpperCase()}${operation.id.slice(1)}${part}`;

    return Object.hasOwn(schemas, name)
      ? ((schemas as Record<string, unknown>)[name] as z.ZodType)
      : undefined;
  }

  /**
   * A tool's arguments: the path parameters and query parameters by name, and
   * the JSON body as `body`. A header parameter is left out, as the `api`
   * command leaves it. A required body the empty document satisfies, such as
   * a query's, may be left out.
   *
   * @param operation - The operation.
   * @returns The schema of the arguments.
   */
  private static inputOf(operation: Operation): z.ZodObject {
    const fields = (["Params", "QueryParams"] as const).flatMap((part) => {
      const schema = Tool.schemaOf(operation, part);

      return schema instanceof z.ZodObject ? Object.entries(schema.shape) : [];
    });
    const shape = Object.fromEntries(
      fields.map(([name, field]): [string, z.ZodType] => {
        return [name, name === "project_id" ? field.optional().describe(PROJECT_DEFAULT) : field];
      }),
    );
    if (operation.body === null) {
      return z.object(shape);
    }
    if (Object.hasOwn(shape, "body")) {
      throw new Error(
        `${operation.id} has a parameter called body, which its tool keeps for the body`,
      );
    }
    const body = Tool.schemaOf(operation, "Body") ?? z.record(z.string(), z.unknown());

    return z.object({
      ...shape,
      body: operation.body === "required" && !body.safeParse({}).success ? body : body.optional(),
    });
  }

  /**
   * The schema with every description cut to its first sentence in the JSON
   * Schema a client lists: the spec's descriptions run to paragraphs, every
   * tool carries its own, and the first sentence says on its own what a field
   * is (`api/openapi/AGENTS.md`). Arguments are still checked by the whole
   * schema.
   *
   * @param schema - The schema of a tool's arguments.
   * @returns The same schema, listing shorter descriptions.
   */
  private static withShortDescriptions(schema: z.ZodObject): StandardSchemaWithJSON {
    const standard = schema["~standard"];

    return {
      "~standard": {
        ...standard,
        jsonSchema: {
          input: (options) => {
            return Tool.shortened(standard.jsonSchema.input(options));
          },
          output: (options) => {
            return Tool.shortened(standard.jsonSchema.output(options));
          },
        },
      },
    };
  }

  /**
   * A JSON Schema with every `description` cut to its first sentence.
   *
   * @param node - The schema, or a part of it.
   * @returns The same, with shorter descriptions.
   */
  private static shortened(node: Record<string, unknown>): Record<string, unknown> {
    return Object.fromEntries(
      Object.entries(node).map(([key, value]) => {
        return [
          key,
          key === "description" && typeof value === "string"
            ? Tool.firstSentence(value)
            : Tool.shortenedValue(value),
        ];
      }),
    );
  }

  /**
   * Any value inside a JSON Schema, with the descriptions under it shortened.
   *
   * @param value - A keyword's value.
   * @returns The same, with shorter descriptions.
   */
  private static shortenedValue(value: unknown): unknown {
    if (Array.isArray(value)) {
      return value.map((item) => {
        return Tool.shortenedValue(item);
      });
    }
    if (value === null || typeof value !== "object") {
      return value;
    }

    return Tool.shortened(value as Record<string, unknown>);
  }
}
