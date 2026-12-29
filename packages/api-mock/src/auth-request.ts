/**
 * An application's OAuth authorization request that a sign-in answers.
 *
 * The mock serves no authorization endpoint, so a test opens the request with
 * `MockHandle.openAuthRequest` and passes its `id` as `auth_request_id`.
 */
import type { CreateSignIn200RequestedBy } from "@zitadel/api/generated/model";

/** One authorization request, as the authorization endpoint stored it. */
export type MockAuthRequest = {
  /** The handle `createSignIn` takes as `auth_request_id`. */
  id: string;
  client: {
    client_id: string;
    /** The project's application the client belongs to. */
    application_id?: string;
    name: string;
    /** The project's own client, which is asked no consent. */
    first_party?: boolean;
    /**
     * For a client nobody registered: the host that serves the metadata
     * document it is known by. Such a client is public, so an answer to a
     * loopback address is one any program on the device could take.
     */
    document_host?: string;
  };
  /** The client's redirect URI, where its answer goes. */
  redirect_uri: string;
  /** The request's `state`, which the answer carries back. */
  state?: string;
  /** The API the client asks a token for (RFC 8707). */
  resource?: string;
  /** The scopes the client asks for, in the request's order. */
  scopes?: readonly string[];
  /** The login name the client expects, from `login_hint`. */
  login_hint?: string;
  /** Whether the client asks for the sign-up page, with `prompt=create`. */
  sign_up?: boolean;
  /** The `slug` of the provider the client wants the person to go to. */
  connection?: string;
};

/** The authorization code a finished sign-in answers the client with. */
export const MOCK_AUTHORIZATION_CODE = "mock-authorization-code";

/** Who asked for the sign-in, as every answer says it. */
export function requestedBy(request: MockAuthRequest): CreateSignIn200RequestedBy {
  const { client_id, application_id, name, first_party, document_host } = request.client;
  const { host, hostname } = new URL(request.redirect_uri);
  return {
    client_id,
    ...(application_id ? { application_id } : {}),
    name,
    redirect_host: host,
    ...(document_host ? { document_host } : {}),
    first_party: first_party === true,
    ...(document_host && isLoopback(hostname) ? { loopback: true } : {}),
  };
}

/** Whether a host is this device, as `domain.IsLoopbackOrigin` reads one. */
function isLoopback(hostname: string): boolean {
  return (
    hostname === "localhost" ||
    hostname.endsWith(".localhost") ||
    hostname.startsWith("127.") ||
    hostname === "[::1]"
  );
}

/** Where the browser goes once the person allowed or refused the request. */
export function answerTo(request: MockAuthRequest, iss: string, allowed: boolean): string {
  const target = new URL(request.redirect_uri);
  if (allowed) {
    target.searchParams.set("code", MOCK_AUTHORIZATION_CODE);
  } else {
    target.searchParams.set("error", "access_denied");
  }
  if (request.state) {
    target.searchParams.set("state", request.state);
  }
  target.searchParams.set("iss", iss);
  return target.toString();
}
