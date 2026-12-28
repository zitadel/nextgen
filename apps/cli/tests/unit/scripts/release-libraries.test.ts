import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

type Versions = {
  go: string;
  cargo: string;
  composer: string;
  maven?: string;
  nuget?: string;
  pypi?: string;
};
type ReleaseLibrariesModule = {
  goTags: (version: string) => string[];
  syncVersions: (options: {
    versions: Versions;
    read: (file: string) => Promise<string>;
    write: (file: string, source: string) => Promise<void>;
  }) => Promise<void>;
  publishLibraries: (options: {
    versions: Versions;
    dryRun?: boolean;
    exec: (command: string, args: string[]) => Promise<{ stdout: string }>;
    log: (line: string) => void;
    published?: (name: string, version: string) => Promise<boolean>;
    verify?: (version: string) => Promise<void>;
    token?: string;
  }) => Promise<void>;
};

const repoRoot = fileURLToPath(new URL("../../../../../", import.meta.url));
const libraries = (await import(
  new URL("../../../../../scripts/release-libraries.mjs", import.meta.url).href
)) as ReleaseLibrariesModule;
const versions = { go: "1.2.0", cargo: "1.3.0", composer: "1.4.0" };

async function publish(options: { dryRun?: boolean; versions?: Versions; tags?: boolean }) {
  const commands: string[] = [];
  const lines: string[] = [];
  await libraries.publishLibraries({
    versions: options.versions ?? versions,
    dryRun: options.dryRun,
    exec: async (command, args) => {
      commands.push([command, ...args].join(" "));
      const listed = options.tags && args.includes("ls-remote");
      return { stdout: listed ? "abc refs/tags/x" : "abc" };
    },
    log: (line) => lines.push(line),
    published: async () => options.tags === true,
    verify: async () => {},
    token: "token",
  });
  return { commands, lines };
}

describe("library release", () => {
  it("writes each library's version into its own files", async () => {
    const written = new Map<string, string>();
    await libraries.syncVersions({
      versions,
      read: (file) => readFile(join(repoRoot, file), "utf8"),
      write: async (file, source) => {
        written.set(file, source);
      },
    });

    expect(written.get("packages/auth-rust/Cargo.toml")).toContain('\nversion = "1.3.0"');
    for (const framework of ["axum", "actix"]) {
      expect(written.get(`packages/auth-rust/${framework}/Cargo.toml`)).toContain(
        'zitadel-auth = { path = "..", version = "=1.3.0" }',
      );
      expect(written.get("packages/auth-rust/Cargo.lock")).toContain(
        `name = "zitadel-auth-${framework}"\nversion = "1.3.0"`,
      );
    }
    for (const module of ["gin"]) {
      expect(written.get(`packages/auth-go/${module}/go.mod`)).toContain(
        "go.zitadel.com/auth v1.2.0",
      );
    }
  });

  it("writes the Java, .NET and Python versions", async () => {
    const written = new Map<string, string>();
    await libraries.syncVersions({
      versions: { ...versions, maven: "2.1.0", nuget: "2.2.0", pypi: "2.3.0" },
      read: (file) => readFile(join(repoRoot, file), "utf8"),
      write: async (file, source) => {
        written.set(file, source);
      },
    });

    for (const pom of ["pom.xml", "core/pom.xml", "examples/web/pom.xml"]) {
      expect(written.get(`packages/auth-java/${pom}`)).toContain("<version>2.1.0</version>");
    }
    expect(written.get("packages/auth-dotnet/Directory.Build.props")).toContain(
      "<Version>2.2.0</Version>",
    );
    expect(written.get("packages/auth-python/pyproject.toml")).toContain('\nversion = "2.3.0"');
    expect(written.get("packages/auth-python/uv.lock")).toContain(
      'name = "zitadel-auth"\nversion = "2.3.0"',
    );
  });

  it("dry-runs two Go tags, the crates in order and three mirror pushes", async () => {
    const { commands, lines } = await publish({ dryRun: true });

    expect(commands).toEqual([]);
    expect(lines).toEqual([
      "dry run: would push Go tag packages/auth-go/v1.2.0",
      "dry run: would push Go tag packages/auth-go/gin/v1.2.0",
      "dry run: would build a module that requires the tagged versions",
      "dry run: would publish crate zitadel-auth 1.3.0",
      "dry run: would publish crate zitadel-auth-axum 1.3.0",
      "dry run: would publish crate zitadel-auth-actix 1.3.0",
      "dry run: would push packages/auth-php to zitadel/auth-php with tag v1.4.0",
      "dry run: would push packages/auth-php/laravel to zitadel/auth-laravel with tag v1.4.0",
      "dry run: would push packages/auth-php/symfony to zitadel/auth-symfony with tag v1.4.0",
    ]);
  });

  it("skips everything that is already published", async () => {
    const { commands } = await publish({ tags: true });

    expect(commands.filter((command) => !command.includes("ls-remote"))).toEqual([]);
  });

  it("pushes a mirror without the checkout's credential", async () => {
    const { commands } = await publish({});

    for (const command of commands.filter((line) => line.includes("x-access-token"))) {
      expect(command).toContain("-c http.https://github.com/.extraheader= ");
    }
  });

  it("publishes nothing below 1.0.0", async () => {
    const { commands } = await publish({
      versions: { go: "0.1.0", cargo: "0.1.0", composer: "0.1.0" },
    });

    expect(commands).toEqual([]);
  });

  it("refuses a Go major version that would need a new module path", async () => {
    await expect(publish({ versions: { ...versions, go: "2.0.0" } })).rejects.toThrow(
      "new module path",
    );
  });
});
