import type { Parsed } from "@zitadel/config/idp";

import type { Questions } from "@/lib/ui";
import type { ZitadelClient } from "@/lib/backend";

import type { ENVIRONMENT_KEYS } from "./keys";

/** One value an environment holds, by name. */
export type EnvironmentKey = (typeof ENVIRONMENT_KEYS)[number];

/** The values found in one source, by name. */
export type Values = Partial<Record<EnvironmentKey, string>>;

/** One resolved value and where it came from. */
export type Resolved = Readonly<{ value: string; source: string }>;

/** One place the chain looked, and which keys it supplied. */
export type Consulted = Readonly<{
  source: string;
  /** Whether the flag was given, or the file exists. */
  present: boolean;
  /** The keys this source supplied that no earlier source had. */
  supplied: readonly EnvironmentKey[];
}>;

/**
 * How a server is told from what a person gave, so the environment does not
 * have to know what a server is: the command that resolves one passes it.
 */
export interface ServerAddresses {
  /**
   * The server a `--server` flag names, or the default one.
   *
   * @param input - The folder, for `local`, and the flag, if one was given.
   * @returns The server's address.
   */
  resolve(input: { cwd: string; serverFlag?: string }): Promise<{ value: string }>;

  /**
   * A typed answer, checked as a server address.
   *
   * @param value - What was typed.
   * @returns The address, or what is wrong with it.
   */
  parse(value: string): Parsed<string>;

  /**
   * A server address as its origin.
   *
   * @param value - The address.
   * @returns The origin.
   * @throws {ZitadelError} `E_VALIDATION` when it is not an http(s) URL.
   */
  origin(value: string): string;
}

/** What {@link Environment.resolve} reads. */
export type ResolveEnvironmentInput = Readonly<{
  cwd: string;
  env: NodeJS.ProcessEnv;
  serverFlag?: string;
  /** How a server address is told from what was given; the command's. */
  servers: ServerAddresses;
  envName?: string;
  envFile?: string;
  /** What `--project` was given: the project to act on, ahead of every other source. */
  projectFlag?: string;
  /**
   * The project `zitadel project use` chose, the last source of all: read only
   * where nothing else names a project, and on the server it was chosen on.
   */
  chosenProject?: Readonly<{ server: string; projectId: string }>;
}>;

/** What {@link Environment.requireInteractive} asks with, and whether it may. */
export type InteractiveOptions = {
  cwd: string;
  interactive: boolean;
  ask: Questions;
};

/** One `.env.<name>.local` file that binds an environment to a project. */
export type BoundEnvironment = { name: string; file: string; values: Values };

/** What the first deploy of a project published. */
export type InitialDeployment = {
  readonly releaseId: string;
  readonly contentHash: string;
  readonly deploymentId: string;
  readonly origins: readonly string[];
};

/** What {@link Environment.deployInitialRelease} publishes, to whom, and how it reports. */
export type InitialReleaseInput = {
  client: ZitadelClient;
  projectId: string;
  cwd: string;
  env: Record<string, string | undefined>;
  json?: boolean;
  color?: boolean;
  message: string;
  narrate: (notices: readonly string[]) => void;
};
