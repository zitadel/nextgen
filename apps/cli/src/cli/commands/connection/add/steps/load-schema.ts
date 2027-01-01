import type { EnableServices, Fact } from "@/cli/commands/connection/add/shared";
import { WizardStep } from "@/lib/wizard";

/**
 * What the step is given by the command.
 */
type Deps = Pick<EnableServices, "loadSchemaTarget">;

/**
 * Reads the schema the provider is added to.
 */
export class LoadSchema extends WizardStep<"target", Fact<"target">, Fact<"flags">> {
  /**
   * The step's name, which a wizard refuses to hold twice.
   */
  readonly key = "target";

  /**
   * What the command gives the step.
   */
  private readonly deps: Deps;

  /**
   * @param deps - What the command gives the step.
   */
  constructor(deps: Deps) {
    super();
    this.deps = deps;
  }

  /**
   * Load the schema, before anything is asked.
   *
   * @param needs - What the run starts from.
   * @returns What the run read.
   * @throws {@link ZitadelError} When the schema cannot be chosen.
   */
  async run(needs: Fact<"flags">): Promise<Fact<"target">> {
    return {
      target: await this.deps.loadSchemaTarget(needs.flags),
    };
  }
}
