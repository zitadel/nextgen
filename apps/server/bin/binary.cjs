"use strict";

// CommonJS, so a CommonJS caller can require() it: the test kit's CJS build,
// which Playwright loads on its require() path. bin/binary.js re-exports it
// for ES module callers.

const { chmodSync, existsSync } = require("node:fs");
const { dirname, join } = require("node:path");

/**
 * The platforms the server binary is published for, and the package that holds
 * each. This is the one list in the repository of which platform maps to which
 * package: the wrapper and the CLI both resolve the binary from here, and tests
 * check it against this package's `optionalDependencies` and the release
 * manifest so the three cannot drift apart.
 */
const supportedPlatforms = [
  { platform: "darwin", arch: "arm64", packageName: "@zitadel/server-darwin-arm64" },
  { platform: "darwin", arch: "x64", packageName: "@zitadel/server-darwin-x64" },
  { platform: "linux", arch: "arm64", packageName: "@zitadel/server-linux-arm64" },
  { platform: "linux", arch: "x64", packageName: "@zitadel/server-linux-x64" },
  { platform: "win32", arch: "x64", packageName: "@zitadel/server-win32-x64" },
];

/** The package that holds the server binary for a platform. Throws where there is none. */
function platformPackageName(platform = process.platform, arch = process.arch) {
  const match = supportedPlatforms.find((candidate) => {
    return candidate.platform === platform && candidate.arch === arch;
  });
  if (!match) {
    const supported = supportedPlatforms
      .map((candidate) => `${candidate.platform}/${candidate.arch}`)
      .join(", ");
    throw new Error(
      `Unsupported platform for @zitadel/server: ${platform}/${arch}. Supported: ${supported}.`,
    );
  }
  return match.packageName;
}

/**
 * Where the `nextgen` server binary for a platform is, without looking at the
 * file: the platform package must be installed, but the binary need not be built.
 * The platform package is an optional dependency of this package, so it is
 * resolved from here, where a strict package manager exposes it, and not from
 * the caller.
 */
function serverBinaryPath(platform = process.platform, arch = process.arch) {
  const packageName = platformPackageName(platform, arch);
  let manifestPath;
  try {
    manifestPath = require.resolve(`${packageName}/package.json`);
  } catch (error) {
    throw new Error(
      `Missing ${packageName}. Reinstall @zitadel/server so npm can install the optional platform package.`,
      { cause: error },
    );
  }
  return join(dirname(manifestPath), "bin", platform === "win32" ? "nextgen.exe" : "nextgen");
}

/** The server binary for a platform, ready to run: it must exist, and is made executable. */
function resolveServerBinary(platform = process.platform, arch = process.arch) {
  const binaryPath = serverBinaryPath(platform, arch);
  if (!existsSync(binaryPath)) {
    throw new Error(
      `Missing Zitadel server binary at ${binaryPath}. Reinstall ${platformPackageName(platform, arch)}.`,
    );
  }
  ensureExecutable(binaryPath, platform);
  return binaryPath;
}

/**
 * Makes the binary executable. Packing a tarball can drop the executable bit, so
 * it is restored here rather than trusted. Windows has no such bit.
 */
function ensureExecutable(binaryPath, platform = process.platform) {
  if (platform === "win32") {
    return;
  }
  try {
    chmodSync(binaryPath, 0o755);
  } catch (error) {
    throw new Error(
      `Zitadel server binary at ${binaryPath} is not executable and could not be fixed.`,
      {
        cause: error,
      },
    );
  }
}

module.exports = {
  supportedPlatforms,
  platformPackageName,
  serverBinaryPath,
  resolveServerBinary,
  ensureExecutable,
};
