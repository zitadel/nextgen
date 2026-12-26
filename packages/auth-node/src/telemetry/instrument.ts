import {
  type Attributes,
  type MeterProvider,
  metrics,
  type Span,
  SpanStatusCode,
  trace,
  type TracerProvider,
} from "@opentelemetry/api";

import { ZitadelAuthError } from "../failure/failure.ts";
import { ZitadelAttributes as names } from "./attributes.ts";
import { cacheChannel, diagnostics, type ZitadelOperation } from "./channel.ts";

const scope = "@zitadel/auth";

/**
 * The metric that each span also counts, with the attributes of the count.
 */
const counted: Readonly<Record<string, readonly [string, readonly string[]]>> = {
  [names.spanTokenRequest]: [names.metricTokenRequests, [names.grantType, names.errorCode]],
  [names.spanSessionRenew]: [names.metricSessionRenewals, [names.renewalResult]],
  [names.spanGuardDecide]: [names.metricGuardResults, [names.guardName, names.guardResult]],
  [names.spanKeysFetch]: [names.metricKeysFetches, [names.keysReason]],
};

const spans = Object.entries(names)
  .filter(([key]) => key.startsWith("span"))
  .map(([, value]) => value);

/**
 * Sends the spans and metrics of the library to OpenTelemetry. Without a
 * provider it uses the global one. Disposing ends it.
 *
 * @throws ZitadelAuthError `config_invalid` on a runtime without diagnostics channels.
 * @example
 * ```ts
 * using telemetry = instrument();
 * ```
 */
export function instrument(
  options: {
    readonly tracerProvider?: TracerProvider | undefined;
    readonly meterProvider?: MeterProvider | undefined;
  } = {},
): Disposable {
  const channels = diagnostics();
  if (channels === undefined) {
    throw new ZitadelAuthError("config_invalid", { field: "telemetry" });
  }
  const tracer = (options.tracerProvider ?? trace.getTracerProvider()).getTracer(scope);
  const meter = (options.meterProvider ?? metrics.getMeterProvider()).getMeter(scope);
  const duration = meter.createHistogram(names.metricDuration, { unit: "s" });
  const counters = new Map(
    [
      names.metricTokenRequests,
      names.metricSessionRenewals,
      names.metricGuardResults,
      names.metricKeysFetches,
      names.metricCacheLookups,
      names.metricProofsRepeated,
    ].map((name) => [name as string, meter.createCounter(name)]),
  );
  const open = new WeakMap<ZitadelOperation, { span: Span; started: number }>();
  const undo: (() => void)[] = [];

  for (const operation of spans) {
    const channel = channels.tracingChannel<string, ZitadelOperation>(operation);
    const failed = new WeakMap<ZitadelOperation, string>();
    const handlers = {
      start: (message: ZitadelOperation) => {
        open.set(message, { span: tracer.startSpan(operation), started: performance.now() });
      },
      asyncEnd: (message: ZitadelOperation) => {
        const found = open.get(message);
        if (found === undefined) {
          return;
        }
        open.delete(message);
        const { span, started } = found;
        const code = failed.get(message);
        const attributes = {
          ...message.attributes,
          ...(code !== undefined && { [names.errorCode]: code }),
        } as Attributes;
        span.setAttributes(attributes);
        if (code !== undefined) {
          // The text of an error can come from the server, so it is left out.
          span.setStatus({ code: SpanStatusCode.ERROR, message: code });
        }
        span.end();
        duration.record((performance.now() - started) / 1000, {
          [names.operation]: operation,
          ...(code !== undefined && { [names.errorCode]: code }),
        });
        const count = counted[operation];
        if (count !== undefined) {
          const [metric, keys] = count;
          counters
            .get(metric)
            ?.add(
              1,
              Object.fromEntries(
                keys.flatMap((key) => (key in attributes ? [[key, attributes[key]]] : [])),
              ) as Attributes,
            );
        }
      },
      error: (message: ZitadelOperation & { readonly error?: unknown }) => {
        const { error } = message;
        failed.set(message, ZitadelAuthError.is(error) ? error.code : "");
      },
    };
    const subscribers = handlers as unknown as Parameters<typeof channel.subscribe>[0];
    channel.subscribe(subscribers);
    undo.push(() => channel.unsubscribe(subscribers));
  }

  const cache = (message: unknown): void => {
    const { kind, result } = message as { kind: string; result: string };
    if (result === "repeated") {
      counters.get(names.metricProofsRepeated)?.add(1, { [names.proofKind]: kind });
    } else {
      counters
        .get(names.metricCacheLookups)
        ?.add(1, { [names.cacheKind]: kind, [names.cacheResult]: result });
    }
  };
  channels.subscribe(cacheChannel, cache);
  undo.push(() => channels.unsubscribe(cacheChannel, cache));

  return {
    [Symbol.dispose]() {
      for (const one of undo.splice(0)) {
        one();
      }
    },
  };
}
