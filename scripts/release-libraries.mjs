#!/usr/bin/env node
/**
 * The release of the auth libraries, beside the product release
 * (scripts/release.mjs). Each language has its own version line.
 *
 * `version` runs `changeset version` and copies each library's new version
 * into the files its own toolchain reads. `publish` tags the Go modules,
 * publishes the crates and pushes the PHP packages to their read-only
 * repositories. Every publish step skips what is already published, so a
 * failed release runs again. The npm library is published by `changeset
 * publish`, with the product packages.
 *
 * Usage: node scripts/release-libraries.mjs <version|sync|publish> [--dry-run]
 */
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

import { forwardedArgs, isDirectRun, run, runCapture } from "./dev-process.mjs";
import { LIBRARY_RELEASE_PACKAGES } from "./release-manifest.mjs";

const repoRoot = fileURLToPath(new URL("..", import.meta.url));

const GO_ROOT = "go.zitadel.com/auth";
// The released Go modules, as folders below packages/auth-go. The root comes
// first: the others require it.
export const GO_MODULES = ["", "gin"];
// In publish order: the framework crates depend on the core crate.
export const CRATES = [
  { name: "zitadel-auth", manifest: "Cargo.toml" },
  { name: "zitadel-auth-axum", manifest: "axum/Cargo.toml" },
  { name: "zitadel-auth-actix", manifest: "actix/Cargo.toml" },
];
export const PHP_MIRRORS = [
  { repository: "zitadel/auth-php", prefix: "packages/auth-php" },
  { repository: "zitadel/auth-laravel", prefix: "packages/auth-php/laravel" },
  { repository: "zitadel/auth-symfony", prefix: "packages/auth-php/symfony" },
];

// Every Maven module names the version of the parent, the examples too.
export const MAVEN_POMS = [
  "",
  "core",
  "mcp",
  "servlet",
  "spec",
  "examples/api",
  "examples/hosted",
  "examples/mcp",
  "examples/web",
];

// Replaces the one match of `pattern`, and fails when the file no longer has
// the line: a silent miss would release a stale version.
function replaceVersion(source, pattern, version, file) {
  if (!pattern.test(source)) {
    throw new Error(`${file}: no version line matches ${pattern}`);
  }
  return source.replace(pattern, (_, before, after = "") => `${before}${version}${after}`);
}

/**
 * The files of one library with `version` written into them. `read` and
 * `write` take paths relative to the repository root.
 */
export async function syncVersions({ versions, read, write }) {
  const edit = async (file, edits) => {
    let source = await read(file);
    for (const [pattern, version] of edits) {
      source = replaceVersion(source, pattern, version, file);
    }
    await write(file, source);
  };

  const cargo = versions.cargo;
  const ownVersion = /^(\[package\]\n(?:(?!\[).*\n)*?version = ")[^"]*(")/m;
  await edit("packages/auth-rust/Cargo.toml", [[ownVersion, cargo]]);
  for (const name of ["axum", "actix"]) {
    await edit(`packages/auth-rust/${name}/Cargo.toml`, [
      [ownVersion, cargo],
      // The released requirement is exact; the dev-dependency names no version.
      [/^(zitadel-auth = \{ path = "\.\.", version = ")=?[^"]*(")/m, `=${cargo}`],
    ]);
  }
  const locked = (name) => [new RegExp(`(name = "${name}"\\nversion = ")[^"]*(")`), cargo];
  await edit(
    "packages/auth-rust/Cargo.lock",
    CRATES.map(({ name }) => locked(name)),
  );
  await edit("packages/auth-rust/fuzz/Cargo.lock", [locked("zitadel-auth")]);

  for (const module of GO_MODULES.slice(1)) {
    await edit(`packages/auth-go/${module}/go.mod`, [
      [/^((?:require )?\s*go\.zitadel\.com\/auth )v\S+/m, `v${versions.go}`],
    ]);
  }
  // The framework packages require `zitadel/auth` at `self.version`, so
  // Composer files hold no version: Packagist reads the mirror's tag. SwiftPM
  // reads the tag too.

  const { maven, nuget, pypi } = versions;
  if (maven) {
    const parent = /(<artifactId>auth-parent<\/artifactId>\s*<version>)[^<]*(<\/version>)/;
    for (const module of MAVEN_POMS) {
      const file = ["packages/auth-java", module, "pom.xml"].filter(Boolean).join("/");
      await edit(file, [[parent, maven]]);
    }
  }
  if (nuget) {
    await edit("packages/auth-dotnet/Directory.Build.props", [
      [/(<Version>)[^<]*(<\/Version>)/, nuget],
    ]);
  }
  if (pypi) {
    await edit("packages/auth-python/pyproject.toml", [
      [/^(\[project\]\n(?:(?!\[).*\n)*?version = ")[^"]*(")/m, pypi],
    ]);
    await edit("packages/auth-python/uv.lock", [
      [/(name = "zitadel-auth"\nversion = ")[^"]*(")/, pypi],
    ]);
  }
}

export async function readVersions(root = repoRoot) {
  const versions = {};
  for (const { dir, kind } of LIBRARY_RELEASE_PACKAGES) {
    versions[kind] = JSON.parse(await readFile(join(root, dir, "package.json"), "utf8")).version;
  }
  return versions;
}

export function goTags(version) {
  return GO_MODULES.map((module) =>
    ["packages/auth-go", module, `v${version}`].filter(Boolean).join("/"),
  );
}

// A library is released from 1.0.0 on; before that its carrier only holds the
// place. A dry run shows every step regardless.
function released(version) {
  return !/^0\./.test(version);
}

// actions/checkout stores a header with the workflow's token for github.com,
// which would win over the token in a mirror's URL.
const NO_CHECKOUT_CREDENTIAL = ["-c", "http.https://github.com/.extraheader="];

async function tagExists(exec, remote, tag, config = []) {
  const { stdout } = await exec("git", [
    ...config,
    "ls-remote",
    "--tags",
    remote,
    `refs/tags/${tag}`,
  ]);
  return stdout.trim() !== "";
}

async function publishGo({ version, dryRun, exec, log, verify }) {
  if (Number(version.split(".")[0]) > 1) {
    throw new Error(`Go ${version}: a major version above 1 needs a new module path`);
  }
  const missing = [];
  for (const tag of goTags(version)) {
    if (dryRun) {
      log(`dry run: would push Go tag ${tag}`);
    } else if (await tagExists(exec, "origin", tag)) {
      log(`Go tag ${tag} exists; skipped`);
    } else {
      missing.push(tag);
    }
  }
  if (missing.length > 0) {
    for (const tag of missing) {
      await exec("git", ["tag", tag, "HEAD"]);
    }
    await exec("git", ["push", "--atomic", "origin", ...missing.map((tag) => `refs/tags/${tag}`)]);
  }
  if (dryRun) {
    log("dry run: would build a module that requires the tagged versions");
  } else {
    await verify(version);
  }
}

// Builds a module outside the monorepo against the tags, so the nested modules
// compile with the tagged root and not with their `replace` lines.
export async function verifyGoModules(version, exec) {
  const dir = await mkdtemp(join(tmpdir(), "zitadel-auth-release-"));
  const modules = GO_MODULES.map((module) => [GO_ROOT, module].filter(Boolean).join("/"));
  const options = { cwd: dir, env: { ...process.env, GOWORK: "off", GOFLAGS: "-mod=mod" } };
  try {
    await exec("go", ["mod", "init", "release.test/check"], options);
    await writeFile(
      join(dir, "main.go"),
      `package main\n\nimport (\n${modules.map((path) => `\t_ "${path}"\n`).join("")})\n\nfunc main() {}\n`,
    );
    await exec("go", ["get", ...modules.map((path) => `${path}@v${version}`)], options);
    await exec("go", ["build", "./..."], options);
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}

async function publishCrates({ version, dryRun, exec, log, published }) {
  for (const { name } of CRATES) {
    if (dryRun) {
      log(`dry run: would publish crate ${name} ${version}`);
    } else if (await published(name, version)) {
      log(`crate ${name} ${version} is published; skipped`);
    } else {
      await exec("cargo", ["publish", "--locked", "-p", name], {
        cwd: join(repoRoot, "packages/auth-rust"),
      });
    }
  }
}

async function cratePublished(name, version) {
  const response = await fetch(`https://crates.io/api/v1/crates/${name}/${version}`, {
    headers: { "user-agent": "zitadel-release" },
  });
  if (response.status === 404) {
    return false;
  }
  if (!response.ok) {
    throw new Error(`crates.io answered ${response.status} for ${name} ${version}`);
  }
  return true;
}

async function publishPhp({ version, dryRun, exec, log, token }) {
  const tag = `v${version}`;
  for (const { repository, prefix } of PHP_MIRRORS) {
    if (dryRun) {
      log(`dry run: would push ${prefix} to ${repository} with tag ${tag}`);
      continue;
    }
    if (!token) {
      throw new Error("PHP_MIRROR_TOKEN is not set");
    }
    const remote = `https://x-access-token:${token}@github.com/${repository}.git`;
    if (await tagExists(exec, remote, tag, NO_CHECKOUT_CREDENTIAL)) {
      log(`${repository} has ${tag}; skipped`);
      continue;
    }
    const commit = (await exec("git", ["subtree", "split", `--prefix=${prefix}`])).stdout.trim();
    await exec("git", [
      ...NO_CHECKOUT_CREDENTIAL,
      "push",
      "--atomic",
      remote,
      `${commit}:refs/heads/main`,
      `${commit}:refs/tags/${tag}`,
    ]);
  }
}

export async function publishLibraries({
  versions,
  dryRun = false,
  exec = (command, args, options) => runCapture(command, args, { cwd: repoRoot, ...options }),
  log = console.log,
  published = cratePublished,
  verify = (version) => verifyGoModules(version, exec),
  token = process.env.PHP_MIRROR_TOKEN,
}) {
  const steps = [
    ["go", publishGo],
    ["cargo", publishCrates],
    ["composer", publishPhp],
  ];
  for (const [kind, publish] of steps) {
    const version = versions[kind];
    if (!dryRun && !released(version)) {
      log(`${kind} library ${version}: not released before 1.0.0`);
      continue;
    }
    await publish({ version, dryRun, exec, log, published, verify, token });
  }
}

async function commandSync() {
  await syncVersions({
    versions: await readVersions(),
    read: (file) => readFile(join(repoRoot, file), "utf8"),
    write: (file, source) => writeFile(join(repoRoot, file), source),
  });
}

export async function main(args = forwardedArgs()) {
  const [command, ...flags] = args;
  const dryRun = flags.includes("--dry-run") || process.env.RELEASE_DRY_RUN === "1";
  switch (command) {
    case "version":
      await run("corepack", ["pnpm", "exec", "changeset", "version"], { cwd: repoRoot });
      return await commandSync();
    case "sync":
      return await commandSync();
    case "publish":
      return await publishLibraries({ versions: await readVersions(), dryRun });
    default:
      throw new Error(
        "usage: node scripts/release-libraries.mjs <version|sync|publish> [--dry-run]",
      );
  }
}

if (isDirectRun(import.meta.url)) {
  try {
    await main();
  } catch (error) {
    console.error(error instanceof Error ? error.message : String(error));
    process.exitCode = 1;
  }
}
