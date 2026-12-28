import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";

// Each library compares its own code with its own section of parity.json. This
// test compares the sections with each other: every type that one library has,
// every other library has too, or `differences` says why not.
const parity = JSON.parse(readFileSync(new URL("parity.json", import.meta.url), "utf8"));
const languages = ["go", "rust", "php", "node", "dotnet"].filter((name) => parity[name]);

// A type name starts with Zitadel. The letter case of an initialism differs
// between the languages.
const types = (section) =>
  new Set(
    Object.values(section)
      .flat()
      .filter((name) => /^Zitadel[A-Z]/.test(name))
      .map((name) => name.replace(/(Interface|Exception)$/, "").toLowerCase()),
  );

test("every library has the same types", {
  skip: languages.length < 2 && "only one library has a section",
}, () => {
  const reasons = new Set(Object.keys(parity.differences).map((name) => name.toLowerCase()));
  const found = Object.fromEntries(languages.map((name) => [name, types(parity[name])]));
  const all = new Set(languages.flatMap((name) => [...found[name]]));
  const missing = [...all]
    .filter((type) => !reasons.has(type))
    .flatMap((type) =>
      languages.filter((name) => !found[name].has(type)).map((name) => `${name}: ${type}`),
    );
  assert.deepEqual(missing, []);
});

test("every difference has a written reason", () => {
  for (const [name, reason] of Object.entries(parity.differences)) {
    assert.ok(typeof reason === "string" && reason.length > 0, name);
  }
});

// layout.json is the one list of modules, source files and test cases. Each
// library has one entry here: where it lives, which of its files count, and how
// to read the name of a file and of its test cases. `checked` in layout.json
// names the libraries that must match; PARITY_LANGUAGES=rust,node checks others
// by hand. A library in `checked` also needs its files in the `inputs` of the
// parity task in turbo.json.
const layout = JSON.parse(readFileSync(new URL("layout.json", import.meta.url), "utf8"));

// "<module>/<file>"; a file in the root folder belongs to the module auth.
const qualify = (name) => (name.includes("/") ? name : `auth/${name}`);

const libraries = {
  go: {
    root: new URL("../auth-go/", import.meta.url),
    folders: ["."],
    file: /\.go$/,
    parse: (path) => {
      const test = path.endsWith("_test.go");
      return { key: qualify(path.slice(0, test ? -"_test.go".length : -".go".length)), test };
    },
    testCase: /^func (?:Test|Fuzz|Benchmark)(\w+)\(/gm,
  },
  rust: {
    root: new URL("../auth-rust/src/", import.meta.url),
    folders: ["."],
    file: /\.rs$/,
    index: /(^|\/)mod\.rs$/,
    parse: (path) => {
      const test = path.endsWith("_test.rs");
      return { key: qualify(path.slice(0, test ? -"_test.rs".length : -".rs".length)), test };
    },
    // A group is a test fn or a mod at the top level; fns inside a mod are its
    // cases, and are indented.
    testCase:
      /^(?:#\[(?:tokio::)?test\b[^\]]*\]\s*(?:#\[[^\]]*\]\s*)*(?:async )?fn |(?:pub )?mod (?=\w+\s*\{))(\w+)/gm,
  },
  node: {
    root: new URL("../auth-node/", import.meta.url),
    folders: ["src", "test"],
    file: /\.ts$/,
    index: /^src\/(.*\/)?index\.ts$/,
    parse: (path) => ({
      key: qualify(path.replace(/^(src|test)\//, "").replace(/(\.test)?\.ts$/, "")),
      test: path.startsWith("test/"),
    }),
    // A group is a `describe` at the top level, which holds one `it` for each
    // case. A top level `it` counts too, so that it fails the comparison.
    testCase: /^(?:describe|it|test)(?:\.each\([\s\S]*?\))?\(\s*["'`](.+?)["'`]\s*,/gm,
  },
  php: {
    root: new URL("../auth-php/", import.meta.url),
    folders: ["src", "tests"],
    file: /\.php$/,
    // One class per file: the module folders and the test cases count, not the
    // file names.
    byModule: true,
    parse: (path) => {
      const parts = path.split("/");
      return {
        key: parts.length > 2 ? parts[1].toLowerCase() : "auth",
        test: parts[0] === "tests",
      };
    },
    testCase: /function test(\w+)\(/g,
  },
  dotnet: {
    root: new URL("../auth-dotnet/", import.meta.url),
    folders: [
      "src/Zitadel.Auth",
      "src/Zitadel.Auth.AspNetCore",
      "src/Zitadel.Auth.AspNetCore.Mcp",
      "src/Zitadel.Auth.Mcp",
      "tests/Zitadel.Auth.Tests",
    ],
    file: /\.cs$/,
    // Build output of dotnet.
    index: /(^|\/)(bin|obj)\//,
    // C# names files in PascalCase; the layout names them in snake case.
    parse: (path) => {
      const test = path.startsWith("tests/");
      const name = path
        .split("/")
        .slice(2)
        .join("/")
        .replace(test ? /Test\.cs$/ : /\.cs$/, "")
        .replace(/([a-z0-9])([A-Z])/g, "$1_$2")
        .toLowerCase();
      return { key: qualify(name), test };
    },
    // A group is a test method of the test class, or a public class nested in it
    // with one method for each case. Methods of a nested class are indented more.
    testCase:
      /^ {4}(?:\[(?:Fact|Theory)\b.*\n(?: {4}[[ ].*\n)*? {4}public (?:async )?[\w<>]+ |public (?:sealed )?class )(\w+)/gm,
  },
  python: {
    root: new URL("../auth-python/", import.meta.url),
    folders: ["src/zitadel_auth", "tests"],
    file: /\.py$/,
    index: /(^|\/)__init__\.py$/,
    parse: (path) => ({
      key: qualify(path.replace(/^(src\/zitadel_auth|tests)\//, "").replace(/(_test)?\.py$/, "")),
      test: path.startsWith("tests/"),
    }),
    testCase: /^(?:async )?def test_(\w+)\(/gm,
  },
  swift: {
    root: new URL("../auth-swift/", import.meta.url),
    folders: ["Sources/ZitadelAuth", "Sources/ZitadelAuthTestKit", "Tests/ZitadelAuthTests"],
    file: /\.swift$/,
    // Basenames are unique, so a file is <Module><File>.swift.
    parse: (path) => {
      const test = path.startsWith("Tests/");
      const parts = path.replace(/^(Sources|Tests)\/(ZitadelAuthTests\/|ZitadelAuth\/)?/, "").split("/");
      const name = parts.pop().replace(/(Tests)?\.swift$/, "");
      const module = (parts.pop() ?? "Auth").replace(/^ZitadelAuth/, "").toLowerCase();
      const short = name.toLowerCase().startsWith(module) ? name.slice(module.length) : name;
      return { key: `${module}/${(short || module).toLowerCase()}`, test };
    },
    // A group is a `@Test` function or a `@Suite` type at the top level; the
    // tests inside a suite are its cases, and are indented.
    testCase:
      /^@(?:Test|Suite)(?:\([\s\S]*?\))?\s+(?:private )?(?:final )?(?:func|struct|enum|class) (\w+)/gm,
  },
  java: {
    root: new URL("../auth-java/core/src/", import.meta.url),
    folders: ["main/java/com/zitadel/auth", "test/java/com/zitadel/auth"],
    file: /\.java$/,
    // One class per file, as in PHP.
    byModule: true,
    parse: (path) => {
      const parts = path.split("/").slice(5);
      return {
        key: parts.length > 1 ? parts.slice(0, -1).join("/") : "auth",
        test: path.startsWith("test/"),
      };
    },
    // A group is a test method or a @Nested class at the top level of a test
    // class; the cases of a class are indented further.
    testCase:
      /^ {4}(?:(?:@(?:Test|ParameterizedTest|TestFactory)\b.*\n(?: {4}(?: {4})*[@"{}].*\n)* {4}(?!@)(?:[\w<>,.?[\]]+ )+)|(?:@Nested\s+class ))(\w+)/gm,
  },
};

const normalize = (name) => name.toLowerCase().replace(/[^a-z0-9]/g, "");

// An exception that ends in "/" is a folder, one that starts with "**/" is a
// file name in any folder, and any other one is one path.
const excepted = (path, exceptions) =>
  Object.keys(exceptions).some((name) => {
    if (name.startsWith("**/")) {
      return path === name.slice(3) || path.endsWith(name.slice(2));
    }
    return name.endsWith("/") ? path.startsWith(name) : path === name;
  });

const found = ({ root, folders, file, index, parse, testCase }, exceptions) => {
  const sources = new Set();
  const tests = {};
  const paths = folders.flatMap((folder) =>
    readdirSync(new URL(`${folder}/`, root), { recursive: true }).map((path) =>
      `${folder === "." ? "" : `${folder}/`}${path}`.replaceAll("\\", "/"),
    ),
  );
  for (const path of paths) {
    if (!file.test(path) || index?.test(path) || excepted(path, exceptions)) {
      continue;
    }
    const { key, test: isTest } = parse(path);
    if (isTest) {
      const text = readFileSync(new URL(path, root), "utf8");
      const names = [...text.matchAll(testCase)].map((match) => normalize(match[1]));
      tests[key] = [...(tests[key] ?? []), ...names];
    } else {
      sources.add(key);
    }
  }
  return { sources: [...sources].sort(), tests };
};

// The source files and test cases that one library must have.
const wanted = (language, { byModule }) => {
  const missing = layout.missingModules[language] ?? {};
  const skipped = Object.keys(layout.testExceptions[language] ?? {});
  const sources = new Set();
  const tests = {};
  for (const [module, files] of Object.entries(layout.modules)) {
    if (module in missing) {
      continue;
    }
    for (const [name, cases] of Object.entries(files)) {
      const key = byModule ? module : `${module}/${name}`;
      sources.add(key);
      const kept = cases.filter((one) => !skipped.includes(`${module}/${name}#${one}`));
      if (kept.length > 0) {
        tests[key] = [...(tests[key] ?? []), ...kept.map(normalize)];
      }
    }
  }
  return { sources: [...sources].sort(), tests };
};

const sorted = (tests) =>
  Object.fromEntries(Object.entries(tests).map(([key, cases]) => [key, cases.toSorted()]));

const checked = process.env.PARITY_LANGUAGES?.split(",") ?? layout.checked;
for (const language of checked) {
  const library = libraries[language];
  const exceptions = layout.exceptions[language] ?? {};
  test(`${language} has the source files of layout.json`, () => {
    assert.deepEqual(found(library, exceptions).sources, wanted(language, library).sources);
  });
  test(`${language} has the test files and test cases of layout.json`, () => {
    assert.deepEqual(
      sorted(found(library, exceptions).tests),
      sorted(wanted(language, library).tests),
    );
  });
}

// Every list in vectors/*.json is a list of shared cases, unless `vectorData`
// in layout.json says that it is data. Each library records `file#section/id`
// in test-output/vectors.txt when a case passes; the id is the `name` of the
// case, else its index.
const vectorCases = () => {
  const folder = new URL("vectors/", import.meta.url);
  const ids = [];
  const data = new Set();
  for (const file of readdirSync(folder).filter((name) => name.endsWith(".json"))) {
    const walk = (value, section) => {
      if (Array.isArray(value)) {
        const list = `${file}#${section}`;
        if (list in layout.vectorData) {
          data.add(list);
        } else {
          ids.push(...value.map((one, index) => `${list}/${one?.name ?? index}`));
        }
      } else if (value !== null && typeof value === "object") {
        for (const [key, child] of Object.entries(value)) {
          walk(child, section === "" ? key : `${section}.${key}`);
        }
      }
    };
    walk(JSON.parse(readFileSync(new URL(file, folder), "utf8")), "");
  }
  return { ids, data };
};

test("every shared case has its own id", () => {
  const { ids, data } = vectorCases();
  assert.deepEqual(
    ids.filter((id, index) => ids.indexOf(id) !== index),
    [],
  );
  assert.deepEqual([...data].sort(), Object.keys(layout.vectorData).sort());
});

test("every library runs every shared case", () => {
  const { ids } = vectorCases();
  const problems = [];
  for (const language of layout.checked) {
    const record = new URL(`../auth-${language}/test-output/vectors.txt`, import.meta.url);
    let ran;
    try {
      ran = new Set(readFileSync(record, "utf8").split("\n").filter(Boolean));
    } catch {
      problems.push(`${language}: no record, run its test task first`);
      continue;
    }
    const excepted = Object.keys(layout.vectorExceptions[language] ?? {});
    const covers = (name, id) => id === name || id.startsWith(`${name}/`);
    problems.push(
      ...ids
        .filter((id) => !ran.has(id) && !excepted.some((name) => covers(name, id)))
        .map((id) => `${language}: does not run ${id}`),
      ...[...ran].filter((id) => !ids.includes(id)).map((id) => `${language}: unknown ${id}`),
      ...excepted
        .filter((name) => !ids.some((id) => covers(name, id) && !ran.has(id)))
        .map((name) => `${language}: needless exception ${name}`),
    );
  }
  assert.deepEqual(problems, []);
});

test("every exception has a written reason", () => {
  const all = [
    layout.exceptions,
    layout.missingModules,
    layout.testExceptions,
    layout.vectorExceptions,
    { vectorData: layout.vectorData },
  ];
  for (const reasons of all.flatMap((group) => Object.values(group))) {
    for (const [name, reason] of Object.entries(reasons)) {
      assert.ok(typeof reason === "string" && reason.length > 0, name);
    }
  }
});
