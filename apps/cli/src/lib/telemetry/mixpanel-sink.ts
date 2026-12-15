import { createRequire } from "node:module";

import type { Mixpanel as MixpanelClient, Modifiers, Properties } from "mixpanel";

import { resolveTelemetryEndpoint, type TelemetryEndpoint } from "./config";
import { Outbox } from "./outbox";
import { type TelemetrySink, trace } from "./sink";

/** What {@link MixpanelSink.connect} needs to make a sink. */
export type MixpanelSettings = {
  readonly env: NodeJS.ProcessEnv;
  readonly token: string | undefined;
  readonly distinctId: string;
  readonly debug: boolean;
  /**
   * The payload property that names the user an event is keyed by, when it has one. The sink maps
   * it to Mixpanel's identity fields and does not send it.
   */
  readonly userKey?: string;
  /** Makes the Mixpanel client; defaults to the real one. A test seam. */
  readonly init?: (token: string, endpoint: TelemetryEndpoint) => MixpanelClient;
};

/**
 * Maps an event's payload to Mixpanel's identity fields. The install id becomes `$device_id`. An event
 * that names a user is keyed by that user's id, which becomes both `distinct_id` and `$user_id`, so
 * Mixpanel's simplified ID merge attributes it to the person. The user key itself is not sent.
 *
 * @param payload - The event's properties, with `distinct_id` and optionally the user's id.
 * @param userKey - The payload property that holds the user's id, if the sink names one.
 * @returns The properties Mixpanel receives.
 */
export function identifiedProperties(payload: Properties, userKey: string | undefined): Properties {
  const userId = userKey === undefined ? undefined : payload[userKey];
  const rest = Object.fromEntries(
    Object.entries(payload).filter(([key]) => {
      return key !== userKey;
    }),
  );
  if (userId === undefined) {
    return { ...rest, $device_id: payload.distinct_id };
  }
  return { ...rest, distinct_id: userId, $device_id: payload.distinct_id, $user_id: userId };
}

/** Sends events and profiles to the Mixpanel project a token names. */
export class MixpanelSink implements TelemetrySink {
  readonly destination = "mixpanel" as const;

  private readonly client: MixpanelClient;
  private readonly distinctId: string;
  private readonly debug: boolean;
  private readonly userKey: string | undefined;
  private readonly outbox = new Outbox();

  private constructor(
    client: MixpanelClient,
    distinctId: string,
    debug: boolean,
    userKey: string | undefined,
  ) {
    this.client = client;
    this.distinctId = distinctId;
    this.debug = debug;
    this.userKey = userKey;
  }

  /** A sink for the project the token names, or `undefined` when there is none or the client cannot be made. */
  static connect(settings: MixpanelSettings): MixpanelSink | undefined {
    if (!settings.token) {
      return undefined;
    }
    try {
      const init = settings.init ?? defaultInit;
      const client = init(settings.token, resolveTelemetryEndpoint(settings.env));
      return new MixpanelSink(client, settings.distinctId, settings.debug, settings.userKey);
    } catch {
      return undefined;
    }
  }

  track(event: string, payload: Properties): void {
    const identified = identifiedProperties(payload, this.userKey);
    trace(this.debug, () => {
      return `${event} ${JSON.stringify(identified)}`;
    });
    this.outbox.add(
      this.deliver((done) => {
        this.client.track(event, identified, done);
      }),
    );
  }

  /**
   * Writes the install's profile under its device key. Under simplified ID merge Mixpanel files an
   * anonymous event under `$device:<id>`, so the profile has to be keyed the same way to join those
   * events. The profile stays with the install even when a run holds a sign-in.
   *
   * @param payload - The profile's properties, written with `people.set`.
   * @param modifiers - Modifiers such as `$ip`.
   * @param once - Properties written with `people.set_once`, only where the profile lacks them.
   */
  profile(payload: Properties, modifiers: Modifiers, once: Properties = {}): void {
    const profileId = `$device:${this.distinctId}`;
    trace(this.debug, () => {
      return `people.set ${JSON.stringify(payload)}`;
    });
    this.outbox.add(
      this.deliver((done) => {
        this.client.people.set(profileId, payload, modifiers, done);
      }),
    );
    if (Object.keys(once).length === 0) {
      return;
    }
    trace(this.debug, () => {
      return `people.set_once ${JSON.stringify(once)}`;
    });
    this.outbox.add(
      this.deliver((done) => {
        this.client.people.set_once(profileId, once, modifiers, done);
      }),
    );
  }

  flush(timeoutMs: number): Promise<void> {
    return this.outbox.drain(timeoutMs);
  }

  /** Starts one send. It resolves when the client calls back, and also when the client throws. */
  private deliver(send: (done: () => void) => void): Promise<void> {
    return new Promise<void>((resolve) => {
      try {
        send(() => {
          resolve();
        });
      } catch {
        resolve();
      }
    });
  }
}

/** Real Mixpanel client construction, kept apart so a test can swap it. */
function defaultInit(token: string, { host, path }: TelemetryEndpoint): MixpanelClient {
  return loadMixpanel().init(token, { host, path, geolocate: false });
}

/**
 * Loads the Mixpanel SDK so that it can send through a proxy.
 *
 * With `HTTPS_PROXY` or `HTTP_PROXY` set, the SDK builds its agent with
 * `new HttpsProxyAgent(...)` from the `https-proxy-agent` it pins (7.x), which
 * exports the class by name only, so the client fails to be made with
 * `HttpsProxyAgent is not a constructor` and every event is dropped. The
 * module's export is made the class itself before the SDK reads it, and the SDK
 * is loaded here, on first use, for that reason.
 *
 * @returns The SDK.
 */
function loadMixpanel(): typeof import("mixpanel") {
  const own = createRequire(import.meta.url);
  const sdk = own.resolve("mixpanel");
  const fromSdk = createRequire(sdk);
  const agent = fromSdk.resolve("https-proxy-agent");
  const exported = fromSdk(agent) as unknown;
  if (typeof exported !== "function" && own.cache[agent] !== undefined) {
    own.cache[agent].exports = (exported as { HttpsProxyAgent: unknown }).HttpsProxyAgent;
    // An SDK loaded before this took the unusable export with it.
    for (const loaded of Object.keys(own.cache)) {
      if (/[\\/]mixpanel[\\/]/.test(loaded)) {
        delete own.cache[loaded];
      }
    }
  }

  return own("mixpanel") as typeof import("mixpanel");
}
