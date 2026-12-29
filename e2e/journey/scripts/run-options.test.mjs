import assert from "node:assert/strict";
import { test } from "vitest";

import {
  assertOidcMock,
  assertPrebuiltTarballs,
  journeyArgsFromEnv,
  parseLocalJourneyArgs,
} from "./run-options.mjs";

test("local journey defaults to the full framework matrix", () => {
  assert.deepEqual(parseLocalJourneyArgs([]), {
    ci: false,
    concurrency: 5,
    frameworkIds: [
      "next",
      "nuxt",
      "react",
      "vue",
      "angular",
      "solid",
      "svelte",
      "qwik",
      "sveltekit",
      "tanstack-start",
      "solid-start",
      "qwik-router",
      "astro",
      "remix",
    ],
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
  });
});

test("local journey can select one framework and tune concurrency", () => {
  assert.deepEqual(
    parseLocalJourneyArgs([
      "--framework",
      "vue",
      "--concurrency",
      "2",
      "--image",
      "nextgen:test",
      "--keep",
      "--tarballs-dir",
      "/tmp/tarballs",
      "--work-dir",
      "/tmp/journey",
    ]),
    {
      ci: false,
      concurrency: 2,
      frameworkIds: ["vue"],
      image: "nextgen:test",
      keep: true,
      matrix: "full",
      only: "",
      first: "",
      remote: false,
      runtime: "docker",
      packed: false,
      tarballsDir: "/tmp/tarballs",
      workDir: "/tmp/journey",
    },
  );
});

test("local journey can offer a method first on the login", () => {
  assert.deepEqual(parseLocalJourneyArgs(["--framework", "next", "--first", "passkey"]), {
    ci: false,
    concurrency: 5,
    frameworkIds: ["next"],
    image: "",
    keep: false,
    matrix: "full",
    only: "",
    first: "passkey",
    remote: false,
    runtime: "binary",
    packed: false,
    tarballsDir: "",
    workDir: "",
  });
  assert.throws(() => parseLocalJourneyArgs(["--first"]), /requires a value/);
  assert.throws(
    () => parseLocalJourneyArgs(["--first", "passkey-first"]),
    /--first must be "password" or "passkey", got "passkey-first"/,
  );
});

test("local journey can request the binary runtime explicitly", () => {
  assert.deepEqual(parseLocalJourneyArgs(["--runtime", "binary", "--framework", "next"]), {
    ci: false,
    concurrency: 5,
    frameworkIds: ["next"],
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
  });
});

test("--ci runs the full CI journey set in one process", () => {
  const parsed = parseLocalJourneyArgs(["--ci"]);
  assert.equal(parsed.ci, true);
  assert.equal(parsed.matrix, "full");
});

test("--only picks one journey of the --ci set", () => {
  assert.equal(parseLocalJourneyArgs(["--ci", "--only", "fresh-app/vue"]).only, "fresh-app/vue");
  assert.throws(() => parseLocalJourneyArgs(["--only", "fresh-app/vue"]), /add --ci/);
  assert.throws(() => parseLocalJourneyArgs(["--ci", "--only", "vue"]), /<variant>\/<framework>/);
  assert.throws(
    () => parseLocalJourneyArgs(["--ci", "--matrix", "single", "--only", "fresh-app/next"]),
    /drop --matrix/,
  );
});

test("--matrix validates its scope", () => {
  assert.equal(parseLocalJourneyArgs(["--ci", "--matrix", "single"]).matrix, "single");
  assert.equal(parseLocalJourneyArgs(["--ci", "--matrix", "full"]).matrix, "full");
  assert.throws(() => parseLocalJourneyArgs(["--matrix", "half"]), /single or full/);
  assert.throws(() => parseLocalJourneyArgs(["--matrix"]), /requires a value/);
});

test("--matrix without --ci is rejected rather than silently ignored", () => {
  assert.throws(
    () => parseLocalJourneyArgs(["--matrix", "single"]),
    /--matrix only applies with --ci/,
  );
});

test("--ci rejects the flags that pick a single variant's shape", () => {
  assert.throws(
    () => parseLocalJourneyArgs(["--ci", "--framework", "next"]),
    /--ci runs the full CI journey set/,
  );
  assert.throws(
    () => parseLocalJourneyArgs(["--ci", "--first", "passkey"]),
    /--ci runs the full CI journey set/,
  );
  assert.throws(
    () => parseLocalJourneyArgs(["--ci", "--remote"]),
    /--ci runs the full CI journey set/,
  );
});

test("--remote creates the project on the https edge", () => {
  const parsed = parseLocalJourneyArgs(["--framework", "vue", "--first", "passkey", "--remote"]);
  assert.equal(parsed.remote, true);
  assert.deepEqual(parsed.frameworkIds, ["vue"]);
  assert.equal(parsed.first, "passkey");
});

test("the JOURNEY_* variables stand for the options CI sets", () => {
  assert.deepEqual(
    journeyArgsFromEnv({
      JOURNEY_CI: "1",
      JOURNEY_CONCURRENCY: "8",
      JOURNEY_MATRIX: "single",
      JOURNEY_RUNTIME: "binary",
      JOURNEY_TARBALLS_DIR: "dist/release/1.0.0/npm",
      JOURNEY_WORK_DIR: "/tmp/ci-journey",
    }),
    [
      "--ci",
      "--concurrency",
      "8",
      "--matrix",
      "single",
      "--runtime",
      "binary",
      "--tarballs-dir",
      "dist/release/1.0.0/npm",
      "--work-dir",
      "/tmp/ci-journey",
    ],
  );
  assert.deepEqual(journeyArgsFromEnv({ JOURNEY_CI: "0", JOURNEY_MATRIX: "" }), []);
});

test("the command line's arguments win over the JOURNEY_* variables", () => {
  const parsed = parseLocalJourneyArgs([
    ...journeyArgsFromEnv({ JOURNEY_CI: "1", JOURNEY_WORK_DIR: "/tmp/from-env" }),
    "--work-dir",
    "/tmp/from-args",
  ]);
  assert.equal(parsed.ci, true);
  assert.equal(parsed.workDir, "/tmp/from-args");
});

test("JOURNEY_CONCURRENCY reaches the CI lane, whose command line fixes the rest", () => {
  // @zitadel/e2e#journey-local runs `--ci --runtime binary`; the pool size has to come
  // from the environment.
  const parsed = parseLocalJourneyArgs([
    ...journeyArgsFromEnv({ JOURNEY_CONCURRENCY: "8" }),
    "--ci",
    "--runtime",
    "binary",
  ]);
  assert.equal(parsed.ci, true);
  assert.equal(parsed.concurrency, 8);
  assert.throws(
    () => parseLocalJourneyArgs(journeyArgsFromEnv({ JOURNEY_CONCURRENCY: "0" })),
    /--concurrency must be a positive integer/,
  );
});

test("in GitHub Actions the journey refuses to pack its own tarballs", () => {
  const ci = parseLocalJourneyArgs(["--ci"]);
  assert.throws(() => assertPrebuiltTarballs(ci, { GITHUB_RUN_ID: "1" }), /prebuilt tarballs/);
  const handedOver = parseLocalJourneyArgs([
    ...journeyArgsFromEnv({ JOURNEY_TARBALLS_DIR: "dist/release/1.0.0/npm" }),
    "--ci",
  ]);
  assert.doesNotThrow(() => assertPrebuiltTarballs(handedOver, { GITHUB_RUN_ID: "1" }));
  // Run by hand, the runner still packs its own.
  assert.doesNotThrow(() => assertPrebuiltTarballs(ci, {}));
});

test("--packed packs without a turbo run of its own", () => {
  const lane = parseLocalJourneyArgs(["--ci", "--packed"]);
  assert.equal(lane.packed, true);
  assert.doesNotThrow(() => assertPrebuiltTarballs(lane, { GITHUB_RUN_ID: "1" }));
});

test("--ci refuses to run without the mock OIDC provider", () => {
  const missing = "/does/not/exist/oidc-mock";
  assert.throws(() => assertOidcMock({ ci: true }, missing), /--filter=oidc-mock/);
  // Any existing file stands in for the built binary.
  assert.doesNotThrow(() => assertOidcMock({ ci: true }, process.execPath));
  // Run by hand, a missing binary only skips the mock.
  assert.doesNotThrow(() => assertOidcMock({ ci: false }, missing));
});

test("local journey rejects invalid options", () => {
  assert.throws(() => parseLocalJourneyArgs(["--framework", "ember"]), /unsupported/);
  assert.throws(() => parseLocalJourneyArgs(["--concurrency", "0"]), /positive integer/);
  assert.throws(() => parseLocalJourneyArgs(["--image"]), /requires a value/);
  assert.throws(() => parseLocalJourneyArgs(["--tarballs-dir"]), /requires a value/);
  assert.throws(() => parseLocalJourneyArgs(["--runtime", "podman"]), /binary or docker/);
  assert.throws(
    () => parseLocalJourneyArgs(["--image", "test", "--runtime", "binary"]),
    /requires --runtime docker/,
  );
  assert.throws(() => parseLocalJourneyArgs(["--unknown"]), /unknown argument/);
});
