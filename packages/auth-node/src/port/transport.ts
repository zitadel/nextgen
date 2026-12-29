/**
 * The module that the default transport loads. `fetch` and `Agent` are the only
 * parts of `undici` that it uses.
 */
export interface ZitadelUndiciModule {
  readonly fetch: (input: string, init: Record<string, unknown>) => Promise<ZitadelUndiciResponse>;
  readonly Agent: new (options: { readonly allowH2: boolean }) => object;
}

/**
 * The parts of an `undici` response that the transport reads.
 */
export interface ZitadelUndiciResponse {
  readonly status: number;
  readonly statusText: string;
  readonly headers: Iterable<[string, string]>;
  readonly body: ReadableStream<Uint8Array> | null;
}

/**
 * A `fetch` that negotiates HTTP/2 over TLS and falls back to HTTP/1.1 when the
 * server does not speak it. It uses `undici` when the application has installed
 * it, and the runtime's own `fetch` when it has not.
 *
 * The request is read into a `Request` before it is sent, so every redirect mode,
 * signal and header of the caller reaches `undici` unchanged.
 *
 * @example
 * ```ts
 * const transport = createDefaultTransport();
 * const response = await transport("https://issuer.example/token");
 * ```
 */
export function createDefaultTransport(
  load: () => Promise<ZitadelUndiciModule> = async () =>
    (await import("undici")) as unknown as ZitadelUndiciModule,
): typeof fetch {
  let loaded: Promise<{ readonly send: typeof fetch } | undefined> | undefined;

  const sender = (): Promise<{ readonly send: typeof fetch } | undefined> => {
    loaded ??= load().then(
      (undici) => {
        const dispatcher = new undici.Agent({ allowH2: true });
        return {
          send: async (input, init) => {
            const request = new Request(input, init);
            const body = request.body === null ? undefined : await request.arrayBuffer();
            const response = await undici.fetch(request.url, {
              method: request.method,
              headers: [...request.headers],
              body,
              redirect: request.redirect,
              signal: request.signal,
              dispatcher,
            });
            return new Response(response.body, {
              status: response.status,
              statusText: response.statusText,
              headers: [...response.headers],
            });
          },
        };
      },
      () => undefined,
    );
    return loaded;
  };

  return async (input, init) => {
    const transport = await sender();
    return transport ? transport.send(input, init) : globalThis.fetch(input, init);
  };
}
