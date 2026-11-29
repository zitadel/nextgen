import { parseSync, type Plugin } from "vite";

type Program = ReturnType<typeof parseSync>["program"];
type Statement = Program["body"][number];
type ExportNamed = Extract<Statement, { type: "ExportNamedDeclaration" }>;
type VariableDeclaration = Extract<
  NonNullable<ExportNamed["declaration"]>,
  { type: "VariableDeclaration" }
>;
type BindingPattern = VariableDeclaration["declarations"][number]["id"];

/**
 * Says whether a module starts with the `"use client"` directive.
 *
 * Next reads the directive from the module's directive prologue, the string statements at its
 * top, so comments and other directives such as `"use strict"` may come before it.
 *
 * @param program - The parsed module.
 * @returns `true` when the prologue holds `"use client"`.
 */
function isClientModule(program: Program): boolean {
  for (const statement of program.body) {
    if (statement.type !== "ExpressionStatement" || !("directive" in statement)) {
      return false;
    }
    if (statement.directive === "use client") {
      return true;
    }
  }
  return false;
}

/**
 * Lists the names a binding pattern declares, so `export const { a, b: [c] } = value` yields
 * `a` and `c`.
 *
 * @param pattern - The left-hand side of a variable declarator.
 * @returns The bound names, in source order.
 */
function boundNames(pattern: BindingPattern): string[] {
  if (pattern.type === "Identifier") {
    return [pattern.name];
  }
  if (pattern.type === "AssignmentPattern") {
    return boundNames(pattern.left);
  }
  if (pattern.type === "ArrayPattern") {
    return pattern.elements.flatMap((element) => {
      if (!element) {
        return [];
      }
      return element.type === "RestElement" ? boundNames(element.argument) : boundNames(element);
    });
  }
  return pattern.properties.flatMap((property) => {
    return property.type === "RestElement"
      ? boundNames(property.argument)
      : boundNames(property.value);
  });
}

/**
 * Lists the names a module exports.
 *
 * @param program - The parsed module.
 * @returns The exported names, `default` included.
 * @throws An `Error` for `export * from`, whose names cannot be known without loading the
 * other module.
 */
function exportedNames(program: Program): string[] {
  return program.body.flatMap((statement) => {
    if (statement.type === "ExportDefaultDeclaration") {
      return ["default"];
    }
    if (statement.type === "ExportAllDeclaration") {
      if (!statement.exported) {
        throw new Error('a "use client" module cannot use `export *`: its names are unknown');
      }
      return [
        statement.exported.type === "Identifier"
          ? statement.exported.name
          : statement.exported.value,
      ];
    }
    if (statement.type !== "ExportNamedDeclaration") {
      return [];
    }
    const declaration = statement.declaration;
    if (declaration?.type === "VariableDeclaration") {
      return declaration.declarations.flatMap((declarator) => {
        return boundNames(declarator.id);
      });
    }
    if (
      (declaration?.type === "FunctionDeclaration" || declaration?.type === "ClassDeclaration") &&
      declaration.id
    ) {
      return [declaration.id.name];
    }
    return statement.specifiers.map((specifier) => {
      return specifier.exported.type === "Identifier"
        ? specifier.exported.name
        : specifier.exported.value;
    });
  });
}

/**
 * Replaces a `"use client"` module with the references Next gives the server graph.
 *
 * Every export becomes a function that throws when called, and a module without exports becomes
 * an empty module, so none of the module's own code runs.
 *
 * @param code - The JavaScript of a module.
 * @returns The replacement module, or `null` when the module is not a client module.
 * @throws An `Error` when the module does not parse, so a broken client module fails the test run
 * instead of running unstubbed, and when it uses `export *` (see {@link exportedNames}).
 */
export function clientReferenceModule(code: string): string | null {
  if (!code.includes("use client")) {
    return null;
  }
  const { program, errors } = parseSync("module.js", code);
  const [error] = errors;
  if (error) {
    throw new Error(`a module that mentions "use client" does not parse: ${error.message}`);
  }
  if (!isClientModule(program)) {
    return null;
  }
  const lines = exportedNames(program).flatMap((name, index) => {
    const message = JSON.stringify(
      `${name} is a client reference and cannot be called on the server`,
    );
    return [
      `function reference${index}() { throw new Error(${message}); }`,
      `export { reference${index} as ${JSON.stringify(name)} };`,
    ];
  });
  return lines.length > 0 ? lines.join("\n") : "export {};";
}

/**
 * Does what Next does to a `"use client"` module in the server graph the edge entries run in.
 *
 * Next compiles such a module, on the server, into references that throw when called, and runs
 * the real module only in the client graph. Vitest has one graph, where the real module would run
 * against the server build of React, which has no `createContext`. This plugin swaps each such
 * module for its references (see {@link clientReferenceModule}). It reads only the package's own
 * modules: dependencies under `node_modules` are never client modules of this package, and parsing
 * them (React's server build mentions "use client" in its messages) would only cost time.
 *
 * @returns The Vite plugin for the edge project.
 */
export function clientReferences(): Plugin {
  return {
    name: "client-references",
    enforce: "post",
    transform: {
      filter: {
        id: {
          exclude: /\/node_modules\//,
        },
      },
      handler(code) {
        const replacement = clientReferenceModule(code);
        if (replacement === null) {
          return null;
        }
        return {
          code: replacement,
          map: null,
        };
      },
    },
  };
}
