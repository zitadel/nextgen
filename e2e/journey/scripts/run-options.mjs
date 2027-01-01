import { existsSync } from "node:fs";

import { frameworkForId, frameworkIds } from "./frameworks.mjs";

// The options CI sets, as environment variables beside the arguments. CI's
// turbo job cannot pass them after `--`: turbo puts those arguments into the
// cache key of every task in the run (vercel/turborepo#14770), so the
// runner's dependencies would be rebuilt instead of restored.
const ENV_VALUE_OPTIONS = [
  ["JOURNEY_CONCURRENCY", "--concurrency"],
  ["JOURNEY_MATRIX", "--matrix"],
  ["JOURNEY_RUNTIME", "--runtime"],
  ["JOURNEY_TARBALLS_DIR", "--tarballs-dir"],
  ["JOURNEY_WORK_DIR", "--work-dir"],
];

/**
 * The arguments the JOURNEY_* variables stand for (`JOURNEY_CI=1` is
 * `--ci`). They go in front of the command line's own arguments, which win.
 */
export function journeyArgsFromEnv(env) {
  const args = env.JOURNEY_CI === "1" ? ["--ci"] : [];
  for (const [name, flag] of ENV_VALUE_OPTIONS) {
    if (env[name]) {
      args.push(flag, env[name]);
    }
  }
  return args;
}

/**
 * Packing the tarballs takes a `turbo run pack --filter=@zitadel/release` of
 * the runner's own: a second turbo run, whose builds rewrite the dist folders
 * of the CLI, the SDKs, the test kit and the console. Inside a workflow it
 * races the run that started the journey (its build tasks rewrite the dist
 * folders being packed), and beside other e2e lanes it races them, as they
 * read those folders. So there the caller hands over prebuilt tarballs, and a
 * workflow run (GITHUB_RUN_ID) without them stops here. Turbo's journey tasks
 * pass `--packed`: they depend on the builds of what they install, and pack
 * only those, without a turbo run of their own.
 */
export function assertPrebuiltTarballs(options, env) {
  if (options.tarballsDir || options.packed) {
    return;
  }
  if (env.GITHUB_RUN_ID) {
    throw new Error(
      "in GitHub Actions the workflow must hand the journey prebuilt tarballs " +
        "(JOURNEY_TARBALLS_DIR or --tarballs-dir); packing them here would start " +
        "a second turbo run inside the running one",
    );
  }
}

/**
 * The framework lanes start the mock OIDC provider (tools/oidc-mock) when
 * `turbo run build --filter=oidc-mock` has built it; run by hand without it,
 * the specs that need it skip themselves. Under --ci a missing binary stops
 * the run, so those specs never skip silently there.
 */
export function assertOidcMock(options, binary) {
  if (options.ci && !existsSync(binary)) {
    throw new Error(
      `the mock OIDC provider binary is missing (${binary}); ` +
        "build it with `turbo run build --filter=oidc-mock`",
    );
  }
}

export function parseLocalJourneyArgs(args) {
  const parsed = {
    ci: false,
    concurrency: 5,
    frameworkIds: [...frameworkIds],
    image: "",
    keep: false,
    matrix: "full",
    only: "",
    first: "",
    remote: false,
    runtime: "binary",
    packed: false,
    tarballsDir: "",
    workDir: "",
  };
  let explicitFramework = false;
  let explicitFirst = false;
  let explicitMatrix = false;

  for (let index = 0; index < args.length; index += 1) {
    const arg = args[index];
    switch (arg) {
      // A bare separator survives some `pnpm run` forwarding; skip it.
      case "--": {
        break;
      }
      case "--backend": {
        readValue(args, ++index, arg);
        throw new Error(
          [
            "--backend was removed from the journey runner.",
            "The journey now always exercises `npx @zitadel/cli@latest start`.",
            "Remove `--backend`, or pass `--image <docker-tag>` / set ZITADEL_LOCAL_IMAGE to choose the local runtime image.",
          ].join(" "),
        );
      }
      case "--ci": {
        parsed.ci = true;
        break;
      }
      case "--only": {
        parsed.only = readValue(args, ++index, arg);
        if (!/^[a-z-]+\/[a-z-]+$/.test(parsed.only)) {
          throw new Error(
            `--only takes <variant>/<framework>, e.g. fresh-app/vue; got ${parsed.only}`,
          );
        }
        break;
      }
      case "--matrix": {
        parsed.matrix = parseMatrix(readValue(args, ++index, arg));
        explicitMatrix = true;
        break;
      }
      case "--concurrency": {
        parsed.concurrency = parseConcurrency(readValue(args, ++index, arg));
        break;
      }
      case "--framework": {
        const frameworkId = readValue(args, ++index, arg);
        frameworkForId(frameworkId);
        parsed.frameworkIds = [frameworkId];
        explicitFramework = true;
        break;
      }
      case "--image": {
        parsed.image = readValue(args, ++index, arg);
        parsed.runtime = "docker";
        break;
      }
      case "--first": {
        parsed.first = parseFirst(readValue(args, ++index, arg));
        explicitFirst = true;
        break;
      }
      case "--runtime": {
        parsed.runtime = parseRuntime(readValue(args, ++index, arg));
        break;
      }
      case "--tarballs-dir": {
        parsed.tarballsDir = readValue(args, ++index, arg);
        break;
      }
      case "--packed": {
        parsed.packed = true;
        break;
      }
      case "--remote": {
        parsed.remote = true;
        break;
      }
      case "--keep": {
        parsed.keep = true;
        break;
      }
      case "--work-dir": {
        parsed.workDir = readValue(args, ++index, arg);
        break;
      }
      case "--help": {
        parsed.help = true;
        break;
      }
      default: {
        throw new Error(`unknown argument: ${arg}`);
      }
    }
  }

  if (parsed.runtime === "binary" && parsed.image) {
    throw new Error("--image requires --runtime docker");
  }
  if (parsed.only && !parsed.ci) {
    throw new Error("--only picks one journey of the --ci set; add --ci");
  }
  if (parsed.only && explicitMatrix) {
    throw new Error("--only runs one journey; drop --matrix");
  }
  if (parsed.ci) {
    // --ci runs a fixed set of variants (fresh-app matrix, passkey-first
    // login, remote https) in one process, so the flags that pick a single
    // variant's shape have no meaning alongside it.
    const conflicting = [
      explicitFramework && "--framework",
      explicitFirst && "--first",
      parsed.remote && "--remote",
    ].filter(Boolean);
    if (conflicting.length > 0) {
      throw new Error(
        `--ci runs the full CI journey set in one process; drop ${conflicting.join(", ")} (the variant set is fixed)`,
      );
    }
    return parsed;
  }
  // --matrix only shapes the fresh-app lane of the --ci set; without --ci it
  // would be silently ignored, so reject it rather than run a different matrix.
  if (explicitMatrix) {
    throw new Error("--matrix only applies with --ci; drop it or add --ci");
  }
  return parsed;
}

function parseFirst(value) {
  if (value === "password" || value === "passkey") {
    return value;
  }
  throw new Error(`--first must be "password" or "passkey", got ${JSON.stringify(value)}`);
}

function parseMatrix(value) {
  if (value === "single" || value === "full") {
    return value;
  }
  throw new Error(`--matrix must be single or full, got ${value}`);
}

function parseRuntime(value) {
  if (value === "binary" || value === "docker") {
    return value;
  }
  throw new Error(`--runtime must be binary or docker, got ${value}`);
}

function parseConcurrency(value) {
  const concurrency = Number(value);
  if (!Number.isInteger(concurrency) || concurrency < 1) {
    throw new Error(`--concurrency must be a positive integer, got ${value}`);
  }
  return concurrency;
}

function readValue(args, index, flag) {
  const value = args[index];
  if (!value || value.startsWith("--")) {
    throw new Error(`${flag} requires a value`);
  }
  return value;
}
