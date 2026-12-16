import { Args, Flags } from "@oclif/core";
import {
  type ClientId,
  CUSTOM_PROVIDER,
  IDP_PROVIDERS,
  parseClientId,
  parseConnectionSlug,
  parseDisplayName,
  parseIssuer,
  parseScopes,
  RESERVED_SLUGS,
  selectionName,
} from "@zitadel/config/idp";

import { SignInMethodCommand, providerKind } from "@/cli/commands/sign-in/command";
import type { EnableFacts, Fact } from "@/cli/commands/connection/add/shared";
import { Runtime } from "@/lib/runtime";
import { errorMessage } from "@/lib/errors";
import { customExample, ENABLE_FLAG_NAMES } from "@/lib/idp";
import { CommandGroups } from "@/cli/commands/groups";
import type { Admitted, CommandResult } from "@/cli/core";
import { environmentFlags } from "@/cli/core/environment-flags";
import { accepts, parses } from "@/cli/core/flags";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { RealMachine } from "@/lib/server";
import { warnings } from "@/lib/ui";
import { Wizard } from "@/lib/wizard";

import { BuildChange } from "./steps/build-change";
import { ChooseProvider } from "./steps/choose-provider";
import { CollectCredentials } from "./steps/collect-credentials";
import { IntroduceProvider } from "./steps/introduce-provider";
import { LoadSchema } from "./steps/load-schema";
import { PlanChange } from "./steps/plan-change";
import { PreviewChange } from "./steps/preview-change";
import { PublishCredentials } from "./steps/publish-credentials";
import { ReadIssuer } from "./steps/read-issuer";
import { ReadOrigins } from "./steps/read-origins";
import { SelectConnection } from "./steps/select-connection";
import { ShowResult } from "./steps/show-result";
import { WriteFiles } from "./steps/write-files";

/**
 * How a run that names no provider is refused. `<provider>` is not oclif's
 * `required` so that its own refusal, which carries no hint, never answers
 * first; this one names the next move.
 */
const PROVIDER_IS_NAMED_REFUSAL = {
  message: "Name the provider to add",
  hint: `Name it after add, as in \`zitadel connection add ${IDP_PROVIDERS[0]}\`.`,
} as const satisfies Refusal;

/**
 * `zitadel connection add` — add a provider to a Project's sign-in
 * methods.
 *
 * One direct journey: the developer is told what to register with the
 * provider, gives back the credentials, and the Project's configuration is
 * written. It works on the local Project `zitadel project create` made and does not
 * require claiming, because this is the local development path.
 *
 * The client secret never comes from a flag, following `variable set`: it is
 * prompted for, or read from stdin when scripting, so it cannot land in shell
 * history, a process listing, or CI logs.
 */
export default class ConnectionAdd extends SignInMethodCommand {
  static override description =
    "Add a sign-in connection from the catalog, or any OpenID Connect provider, and offer it on the login.";
  static override group = CommandGroups.signIn;
  static override groupOrder = 1;

  static override examples = [
    "<%= config.bin %> connection add google",
    "<%= config.bin %> connection add google --schema customers",
    "<%= config.bin %> connection add google --client-id 1234-abc.apps.googleusercontent.com --non-interactive < secret.txt",
    `<%= config.bin %> connection add ${customExample(ENABLE_FLAG_NAMES)}`,
    `<%= config.bin %> connection add ${customExample(ENABLE_FLAG_NAMES, true)} --client-id abc123 --non-interactive < secret.txt`,
  ];
  static override baseFlags = {
    ...SignInMethodCommand.baseFlags,
    ...environmentFlags,
  };
  static override args = {
    provider: Args.string({
      options: [...IDP_PROVIDERS, CUSTOM_PROVIDER],
      description: `Provider to connect, or "${CUSTOM_PROVIDER}" for any other OpenID Connect provider.`,
    }),
  };
  static override flags = {
    slug: Flags.custom<string>({
      parse: accepts(
        (value) => {
          return parseConnectionSlug(value, RESERVED_SLUGS);
        },
        { blankAsValue: true },
      ),
    })({
      description: "With oidc: name of the connection. Schemas and flows refer to it by this.",
    }),
    "display-name": Flags.custom<string>({
      parse: accepts(parseDisplayName, { blankAsValue: true }),
    })({
      description: "With oidc: name shown on the connection's sign-in button.",
    }),
    issuer: Flags.custom<string>({
      parse: accepts(parseIssuer, { blankAsValue: true }),
    })({
      description:
        "With oidc: issuer URL of the provider. Its endpoints are found by OIDC discovery.",
    }),
    scopes: Flags.custom<string>({
      parse: accepts(parseScopes, { blankAsValue: true }),
    })({
      description:
        "With oidc: scopes the connection requests, separated by spaces or commas. Must include openid. Default: openid profile email.",
    }),
    "client-id": Flags.custom<ClientId>({
      parse: parses(parseClientId, {
        blankAsValue: true,
        refusal: {
          message: "{input} was given an empty value",
          hint: "Pass a value for {input}, or omit it entirely.",
        },
      }),
    })({
      description: "Client id of the application registered with the provider.",
    }),
  };

  static override meta = {
    environment: true,
  };

  /**
   * What `--dry-run` does: the same steps as a real run, which show the change
   * and write nothing.
   *
   * @param admitted - What the command admitted.
   * @returns The result.
   */
  protected async preview(admitted: Admitted<typeof ConnectionAdd>): Promise<CommandResult> {
    return this.wizard(admitted);
  }

  /**
   * What the command does: the steps, in order.
   *
   * @param admitted - What the command admitted.
   * @returns The result.
   */
  protected async apply(admitted: Admitted<typeof ConnectionAdd>): Promise<CommandResult> {
    return this.wizard(admitted);
  }

  /**
   * Add the provider to the schema and its login flows, and publish its
   * credentials to the project.
   *
   * @remarks
   * The steps run in the order they are added: read what the run is about,
   * work out the whole change and refuse what cannot be done, preview it or ask
   * for the credentials, then store them and write the files.
   *
   * @param input.flags - The provider, its settings, the schema and the environment flags.
   * @returns The result.
   * @throws {@link ZitadelError} When no provider is named, a setting is
   *   refused, the schema cannot be chosen, or no flow can offer the provider.
   */
  private async wizard({
    flags: given,
    args,
  }: Admitted<typeof ConnectionAdd>): Promise<CommandResult> {
    // The steps read the provider with the other settings, as one set of flags.
    const flags = { ...given, provider: args.provider };
    if (flags.provider === undefined) {
      throw refusalError(PROVIDER_IS_NAMED_REFUSAL, {});
    }
    this.annotate({ provider_type: providerKind(flags.provider) });

    return await Wizard.named<Fact<"flags">, CommandResult>("connection add")
      .step(
        new ChooseProvider({
          dryRun: this.dryRun,
          nonInteractive: this.nonInteractive,
        }),
      )
      .step(
        new ReadIssuer({
          folder: this.folder,
          env: this.env,
        }),
      )
      .step(
        new LoadSchema({
          loadSchemaTarget: (input) => {
            return this.loadSchemaTarget(input);
          },
        }),
      )
      .step(
        new ReadOrigins({
          connect: () => {
            return this.connect();
          },
        }),
      )
      .step(
        new SelectConnection({
          ask: this.ask,
          dryRun: this.dryRun,
        }),
      )
      .step(
        new PlanChange({
          ask: this.ask,
          machine: new RealMachine(),
          developmentBuild: Runtime.current().isDevelopment() && !this.nonInteractive,
          suggest: this.suggest,
          again: this.again,
        }),
      )
      .step(new IntroduceProvider())
      .endWhen(
        new PreviewChange({
          argsOf: (command) => {
            return this.argsOf(command);
          },
          dryRun: this.dryRun,
          realRun: () => {
            return this.realRun();
          },
          report: (change) => {
            this.report(change);
          },
          said: (change) => {
            return this.said(change);
          },
        }),
      )
      .step(new CollectCredentials())
      .step(new BuildChange())
      .step(
        new PublishCredentials({
          signal: this.signal,
          source: this.meta.source,
        }),
      )
      .step(
        new WriteFiles({
          report: (change) => {
            this.report(change);
          },
          write: (target, change) => {
            return this.write(target, change, undefined);
          },
        }),
      )
      .step(
        new ShowResult({
          said: (change, written) => {
            return this.said(change, written);
          },
          followUps: (changed, leading) => {
            return this.followUps(changed, leading);
          },
          suggest: this.suggest,
        }),
      )
      .finish((state) => {
        return state.answer;
      })
      .run(
        { flags },
        {
          watch: this.watchWizard({
            flow: "oidc_provider_setup",
            with: { entry_point: "standalone" },
            step: (key, known) => {
              const settled = known as Partial<EnableFacts> | undefined;
              return key === "selection" && settled?.selection !== undefined
                ? { choice: { provider_type: selectionName(settled.selection) } }
                : undefined;
            },
          }),
          onUndoError: (key, error) => {
            warnings.report(`Could not take back the ${key} step: ${errorMessage(error)}`);
          },
        },
      );
  }
}
