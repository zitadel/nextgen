import { PublishError } from "@/lib/publish/errors";
import type { StepContext } from "@/lib/publish/pipeline";
import type { Connection } from "@/lib/zitadel";

import { heldVariables } from "./held-variables";

/**
 * The checks a connection gets against the project before the release is built.
 *
 * @remarks
 * The server creates the connections from the bundle, inside the release's own
 * transaction, and holds them to the same rules. Every rule about the file
 * itself, a `client_secret` held as a value included, is the configuration's,
 * and the validate step refuses on it before this runs, so nothing here leaves
 * the machine first. What stays here is what the server cannot check for us:
 * that the variables a connection names are the kind the engine needs, named
 * locally with the file and the variable rather than coming back as one bulk
 * `rel.invalid`.
 *
 * A preview is checked the same way, except that its token may not read the
 * project's variables; that check then belongs to the deploy that merges it.
 *
 * @param ctx - The step's context: the connections and the variables.
 * @returns Nothing when every connection's variables are held as it needs.
 * @throws {@link PublishError} `E_VALIDATION` When a connection's client id and
 *   secret name one variable, or a variable is not the kind its field needs.
 * @throws {@link PublishError} `E_CREDENTIAL_MISSING` When a connection names a
 *   variable the project does not hold.
 * @throws `ForbiddenError` When a deploy's token may not read the
 *   variables.
 */
export async function validateConnections(ctx: StepContext): Promise<void> {
  const connections = ctx.config.connections.all;
  if (connections.length === 0) {
    return;
  }
  const held = await heldVariables(ctx);
  if (held === undefined) {
    return;
  }
  for (const connection of connections) {
    checkCredentialVariables(ctx, connection, held);
  }
}

/**
 * Refuse a connection whose variables are not what the engine needs: they
 * exist, the client id is a plain one it can put in the authorize URL, the
 * client secret is a secret one, and they are not one and the same.
 *
 * @param ctx - The step's context.
 * @param connection - The connection.
 * @param held - The project's variables, and whether each is a secret.
 * @throws {@link PublishError} `E_VALIDATION` When the client id and secret
 *   name one variable, or a variable is not the kind its field needs.
 * @throws {@link PublishError} `E_CREDENTIAL_MISSING` When a named variable is
 *   not held.
 */
function checkCredentialVariables(
  ctx: StepContext,
  connection: Connection,
  held: ReadonlyMap<string, boolean>,
): void {
  const file = connection.path;
  const credentials = connection.credentials;
  if (credentials === undefined) {
    return;
  }
  const uses = [credentials.clientId, credentials.clientSecret].flatMap((credential) => {
    if (credential.kind === "literal") {
      return [];
    }
    return [credential];
  });
  const id = uses.find((use) => {
    return use.field === "client_id";
  });
  const secret = uses.find((use) => {
    return use.field === "client_secret";
  });
  // The two are branded apart, so they are compared as the names they both are.
  const idVariable: string | undefined = id?.variable;
  const secretVariable: string | undefined = secret?.variable;
  if (idVariable !== undefined && idVariable === secretVariable) {
    throw new PublishError(
      `${file}: client_id and client_secret both name the variable ${idVariable}`,
      {
        code: "E_VALIDATION",
        reason: "publish-credentials-share-variable",
        details: { variable: idVariable, file },
      },
    );
  }
  const preview = ctx.mode === "preview";
  for (const use of uses) {
    const field = use.field;
    const variable = use.variable;
    const isSecret = held.get(variable);
    if (isSecret === undefined) {
      throw new PublishError(
        `${file}: ${field} names the variable ${variable}, which the project does not have`,
        {
          code: "E_CREDENTIAL_MISSING",
          reason:
            field === "client_secret"
              ? "publish-connection-secret-missing"
              : "publish-connection-id-missing",
          details: { variable, field, file },
          advice: { preview },
        },
      );
    }
    const wantsSecret = field === "client_secret";
    if (isSecret !== wantsSecret) {
      const kind = isSecret ? "a secret" : "not a secret";
      throw new PublishError(`${file}: ${field} names the variable ${variable}, which is ${kind}`, {
        code: "E_VALIDATION",
        reason: wantsSecret
          ? "publish-connection-secret-not-secret"
          : "publish-connection-id-is-secret",
        details: { variable, field, file, secret: isSecret },
        advice: { preview },
      });
    }
  }
}
