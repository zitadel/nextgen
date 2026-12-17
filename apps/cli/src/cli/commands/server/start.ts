import { Flags } from "@oclif/core";
import { z } from "zod";

import { DockerUnavailableError, LocalRuntime, PortInUseError } from "@/lib/server";
import { type Admitted, type CommandResult, nonBlankString } from "@/cli/core";
import { reads, type Refused, whole } from "@/cli/core/flags";
import type { NextSteps } from "@/cli/core/next-steps";
import { Guidance, type SuggestedCommand } from "@/lib/suggestion";
import { relatedFlags } from "@/lib/suggestion/relations";
import { section } from "@/lib/ui";
import { CommandGroups } from "@/cli/commands/groups";
import { Previewable } from "@/cli/core/previewable";
import { LocalServerCommand } from "@/cli/commands/server-command";
import { BaseCommand } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { Telemetered } from "@/cli/telemetry/telemetered";

const MIN_PORT = 1;
const MAX_PORT = 65_535;

/**
 * A TCP port, refusing what is not a whole number from 1 to 65535, which is no
 * port a server can listen on.
 */
const PORT = {
  schema: whole.pipe(z.number().min(MIN_PORT).max(MAX_PORT)),
  refusal: {
    message: "{value} is not a TCP port",
    hint: "Use a TCP port from {min} to {max}.",
  },
  values: {
    min: MIN_PORT,
    max: MAX_PORT,
  },
} as const satisfies Refused<number>;

/**
 * `zitadel start`: starts this folder's server, or finds it already running.
 * The envelope's `source` names the port the run asked for before a server
 * exists, and the port it actually got afterwards, so an agent that follows it
 * targets the server that was started.
 */
export default class Start extends Telemetered(
  LocalServerCommand(Previewable(BaseCommand), "exact"),
) {
  static override description = "Start a local Zitadel server.";
  static override group = CommandGroups.localServer;
  static override readonly headline = "runtime";
  static override groupOrder = 1;

  static override examples = [
    "<%= config.bin %> start",
    "<%= config.bin %> start --port 8080",
    "<%= config.bin %> start --runtime docker",
  ];
  static override flags = relatedFlags(
    {
      image: nonBlankString({ description: "Container image to run." }),
      port: Flags.custom<number>({
        parse: reads(PORT),
      })({
        description:
          "Local HTTP port. By default this directory keeps the port it had, or takes the first free one from 8080.",
      }),
      runtime: Flags.option({
        description: "Local runtime backend.",
        options: LocalRuntime.BACKENDS,
      })(),
    },
    {
      image: {
        excludedWhen: {
          flags: ["runtime"],
          when: (flags: Record<string, unknown>) => {
            return flags.runtime === "binary";
          },
        },
      },
    },
  );

  /**
   * The server a start is about: the one this folder's plan names, known before
   * the run has a context so that every event and refusal names it.
   *
   * @param flags - The flags as parsed.
   * @param cwd - The directory the run addresses.
   * @returns The API URL of the planned server.
   */
  protected override async sourceOf(flags: Record<string, unknown>, cwd: string): Promise<string> {
    const plan = await this.serverInThisFolder(cwd).plan({
      port: z.number().optional().catch(undefined).parse(flags.port),
      shell: process.env,
    });

    return plan.apiUrl;
  }

  /**
   * Says what the command would do, without doing it.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The result of the dry run.
   */
  protected async preview({ flags }: Admitted<typeof Start>): Promise<CommandResult> {
    const { plan } = await this.planned(flags);
    const { apiUrl, consoleUrl } = plan;
    const dryRun = dryRunResult({
      verb: "start",
      topic: "server",
      noun: "the local Zitadel server",
      next: await this.realRun(),
    });
    const urls = { api: apiUrl, console: consoleUrl };

    if (plan.backend === "docker") {
      return {
        ...dryRun,
        pretty: undefined,
        data: {
          ...(dryRun.data as object),
          runtime: {
            backend: "docker",
            container_name: plan.containerName,
            image: plan.image,
            port: plan.port,
          },
          urls,
        },
        summary: {
          ...dryRun.summary,
          sections: [
            section(
              undefined,
              ["Runtime", "docker"],
              ["Image", plan.image],
              ["Port", String(plan.port)],
              ["API", apiUrl],
              ["Console", consoleUrl],
            ),
          ],
        },
      };
    } else {
      return {
        ...dryRun,
        pretty: undefined,
        data: {
          ...(dryRun.data as object),
          runtime: { backend: "binary", port: plan.port },
          urls,
        },
        summary: {
          ...dryRun.summary,
          sections: [
            section(
              undefined,
              ["Runtime", "binary"],
              ["Port", String(plan.port)],
              ["API", apiUrl],
              ["Console", consoleUrl],
            ),
          ],
        },
      };
    }
  }

  /**
   * Starts the local server, or says it is already running, and reports the
   * server that is running either way.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The result of the run.
   */
  protected async apply({ flags }: Admitted<typeof Start>): Promise<CommandResult> {
    const { server, request } = await this.planned(flags);
    const retry = await this.again("start", {});
    const { runtime: record, alreadyRunning } = await server
      .launch(request)
      .catch(async (error: unknown) => {
        if (error instanceof DockerUnavailableError) {
          throw error.given({ retry });
        }
        if (error instanceof PortInUseError) {
          const [alternatePort] = [LocalRuntime.DEFAULT_PORT, error.port + 1].filter((port) => {
            return port !== error.port;
          });

          throw error.given({
            listeners: await this.machine().listeners(error.port, { timeoutMs: 5000 }),
            alternate: this.suggest({
              id: "start",
              flags: { port: alternatePort },
            }),
          });
        }
        throw error;
      });
    this.meta = { ...this.meta, source: record.server_url };

    const title = alreadyRunning
      ? "Local Zitadel server is already running"
      : "Local Zitadel server is ready";
    const urls = {
      api: record.server_url,
      console: `${record.server_url}/ui/console/`,
    };
    const next: NextSteps<SuggestedCommand> = {
      actions: [
        "Add sign-in to an app: in its directory, or one below this one, create a project with the URL the app is served from, then deploy its configuration.",
        "An agent connected to Zitadel does it with the zitadel-add-login skill, and wires the app with its framework's SDK skill.",
        new Guidance(this.suggest).serverLog(),
      ],
      commands: [
        this.suggest({
          id: "project:create",
          flags: { origin: "<url>", server: "local" },
        }),
      ],
    };

    if (record.backend === "binary") {
      return {
        status: "ok",
        data: {
          title,
          runtime: {
            backend: "binary",
            pid: record.pid,
            log_path: record.log_path,
            server_package: record.server_package,
            server_version: record.server_version,
            port: record.port,
            data_dir: record.data_dir,
            env: record.env ?? LocalRuntime.NO_ENV,
          },
          urls,
        },
        summary: {
          title,
          sections: [
            section(
              undefined,
              ["Process", String(record.pid)],
              ["API", urls.api],
              ["Console", urls.console],
              ["Data", record.data_dir],
            ),
          ],
        },
        next,
      };
    } else {
      return {
        status: "ok",
        data: {
          title,
          runtime: {
            backend: "docker",
            container_name: record.container_name,
            container_id: record.container_id,
            image: record.image,
            port: record.port,
            data_dir: record.data_dir,
            env: record.env ?? LocalRuntime.NO_ENV,
          },
          urls,
        },
        summary: {
          title,
          sections: [
            section(
              undefined,
              ["Container", record.container_name],
              ["API", urls.api],
              ["Console", urls.console],
              ["Data", record.data_dir],
            ),
          ],
        },
        next,
      };
    }
  }

  /**
   * Refuses a runtime the image does not fit and plans the local server, which
   * both a dry run and a start begin with.
   *
   * @param flags - The flags the command accepts.
   * @returns The server of this folder, the request that starts it, and the plan.
   */
  private async planned(flags: Admitted<typeof Start>["flags"]) {
    const server = this.serverInThisFolder();
    const request = {
      port: flags.port,
      backend: flags.runtime,
      image: flags.image,
      shell: this.env,
    };
    const plan = await server.plan(request);
    this.annotate({ runtime: plan.backend });

    return {
      server,
      request,
      plan,
    };
  }
}
