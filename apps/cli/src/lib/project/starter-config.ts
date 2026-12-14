import {
  flowsReadmeContent,
  policiesReadmeContent,
  type SetupPreset,
  type SetupUseCase,
  schemasReadmeContent,
} from "@zitadel/config/defaults";

import { InvalidError, PolicyService, ReqInvalidError, type ZitadelClient } from "@/lib/backend";
import { isCancellation } from "@/lib/errors";
import {
  CONFIG_DIRECTORIES,
  Connection,
  DiskStore,
  FileExistsError,
  type Scaffold,
  SignupPolicy,
  ZitadelConfig,
} from "@/lib/zitadel";

/** What a new project's starter configuration is scaffolded for. */
export type StarterChoices = Readonly<{
  /** Which method the login flow starts with. */
  preset: SetupPreset;
  /** Which fields the user schema asks for. */
  useCase: SetupUseCase;
}>;

/**
 * The README each configuration directory gets, beside the files a person
 * edits. The configuration a new project starts from under `.zitadel/` is a
 * user schema, a login flow, the password and sign-up policies and these;
 * only files are written, and the first deploy publishes them.
 */
const README = "README.md";

/**
 * Plans the configuration against what the folder already has, writing
 * nothing, so a file it would not replace is refused before anything is
 * created on a server.
 *
 * @param cwd - The project root.
 * @param choices - What to scaffold.
 * @param signupPolicy - Whether a project without a sign-up policy gets
 *   the default one; false for a server that does not take the policy yet.
 * @returns The configuration, and the change that writes it.
 * @throws {@link FileExistsError} For the first file it would replace.
 */
export async function planStarterConfig(
  cwd: string,
  choices: StarterChoices,
  signupPolicy = true,
): Promise<Scaffold> {
  const config = await ZitadelConfig.loadKinds(new DiskStore(cwd), [
    "schemas",
    "flows",
    "connections",
    "policies",
  ]);
  return config.scaffold({
    preset: choices.preset,
    useCase: choices.useCase,
    sso: [],
    signupPolicy,
    force: false,
  });
}

/**
 * Whether the server takes a sign-up policy, asked by evaluating one with no
 * settings, which stores nothing. The CLI's own client accepted the body, so
 * a server refusing it as malformed does not know the operation yet. Any
 * other failure says nothing about the policy and is left for the deploy to
 * report.
 *
 * @param client - A client holding the project's secret.
 * @param projectId - The project.
 * @param signal - Aborts the request.
 * @returns `false` only for a server that does not know the policy.
 */
export async function takesSignupPolicy(
  client: ZitadelClient,
  projectId: string,
  signal: AbortSignal,
): Promise<boolean> {
  return new PolicyService(client, projectId)
    .evaluate({
      policy: SignupPolicy.NAME,
      config: {},
      input: { solved_challenge: "zitadel_pow" },
    })
    .then(
      () => {
        return true;
      },
      (error: unknown) => {
        if (isCancellation(error) || signal.aborted) {
          throw error;
        }
        return !(error instanceof InvalidError && error.cause instanceof ReqInvalidError);
      },
    );
}

/**
 * Writes a planned configuration and the README of each directory. A file
 * that is there is never replaced, and a README already there is the
 * developer's and stays.
 *
 * @param cwd - The project root.
 * @param scaffold - What {@link planStarterConfig} planned.
 * @param prose - Spells the commands a README names for the running CLI.
 * @returns The project-relative paths written.
 * @throws {@link FileExistsError} When a planned file appeared since it was planned.
 */
export async function writeStarterConfig(
  cwd: string,
  scaffold: Scaffold,
  prose: (text: string) => string,
): Promise<ReadonlyArray<string>> {
  const store = new DiskStore(cwd);
  const saved = await scaffold.change.save(store, {
    overwrite: false,
    createOnly: (document) => {
      return document instanceof Connection;
    },
  });
  const readmes = await Promise.all(
    [
      { directory: CONFIG_DIRECTORIES.schemas, text: schemasReadmeContent() },
      { directory: CONFIG_DIRECTORIES.flows, text: flowsReadmeContent() },
      { directory: CONFIG_DIRECTORIES.policies, text: policiesReadmeContent() },
    ].map(async (readme): Promise<ReadonlyArray<string>> => {
      const path = `${readme.directory}/${README}`;
      try {
        await store.writeText(path, prose(readme.text), "create");
        return [path];
      } catch (error) {
        if (error instanceof FileExistsError) {
          return [];
        }
        throw error;
      }
    }),
  );
  return [...saved, ...readmes.flat()];
}
