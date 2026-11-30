import type { SessionOptions, SessionStreams } from "./session";
import { Tool, type ToolSelection } from "./tools";

/** What a served session did, once it has ended. */
type Served = Readonly<{
  /** How many tools the session listed. */
  tools: number;
  /** How many tool calls it took. */
  calls: number;
}>;

/** The connection a session sends its calls on, and how it sends them. */
type Connection = Omit<SessionOptions, keyof ToolSelection>;

/**
 * The Zitadel API as a Model Context Protocol server: one tool per operation
 * an operator's agent may call, served on stdio to the client that starts it.
 *
 * What can be a tool is answered without the protocol's library, which is
 * loaded only when a session is served: every other command starts without it.
 */
export class Mcp {
  private readonly selection: ToolSelection;

  /**
   * @param selection - Whether to offer writes, and the tags to narrow to.
   */
  private constructor(selection: ToolSelection) {
    this.selection = selection;
  }

  /**
   * The parts of the API that have tools, as the `api ls` command names them.
   *
   * @returns The tags, in the spec's order.
   */
  static tags(): readonly string[] {
    return Tool.tags();
  }

  /**
   * The server for a selection of tools.
   *
   * @param selection - Whether to offer writes, and the tags to narrow to.
   * @returns The server, not yet serving.
   */
  static offering(selection: ToolSelection): Mcp {
    return new Mcp(selection);
  }

  /**
   * Serves one session until its client closes the input or the run is
   * interrupted.
   *
   * @param connection - The server, the project and the client the calls go through.
   * @param streams - The protocol's input and output, and the run's interrupt.
   * @returns What the session did.
   */
  async serve(connection: Connection, streams: SessionStreams): Promise<Served> {
    const { Session } = await import("./session");
    const session = new Session({ ...this.selection, ...connection });
    await session.serve(streams);

    return {
      tools: session.tools.length,
      calls: session.calls,
    };
  }
}
