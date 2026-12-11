/**
 * OTLP/HTTP metrics, encoded as protobuf by hand: gauges and cumulative
 * monotonic sums of double points with string attributes, which is all the
 * jobs here send. Protobuf because not every backend takes OTLP JSON for
 * metrics (Axiom only when enabled per organization); by hand because the
 * subset is small and the OpenTelemetry SDK would bring five packages for it.
 *
 * Field numbers follow opentelemetry-proto's `metrics/v1/metrics.proto`,
 * `common/v1/common.proto` and `resource/v1/resource.proto`.
 */

/** Where metrics go: the full metrics URL and the headers to send with it. */
export interface OtlpEndpoint {
  url: string;
  headers: Record<string, string>;
}

/**
 * The endpoint `endpoint` names, with `headers` in the form
 * `OTEL_EXPORTER_OTLP_HEADERS` takes (`key=value,key=value`, values
 * percent-encoded), or `undefined` without an HTTPS URL.
 */
export function otlpEndpointFromEnv(
  endpoint: string | undefined,
  headers: string | undefined,
): OtlpEndpoint | undefined {
  const url = endpoint?.trim();
  if (!url || !URL.canParse(url) || new URL(url).protocol !== "https:") return undefined;
  const parsed: Record<string, string> = {};
  for (const pair of (headers ?? "").split(",")) {
    const eq = pair.indexOf("=");
    if (eq <= 0) continue;
    const key = decodeURIComponent(pair.slice(0, eq).trim());
    parsed[key.toLowerCase()] = decodeURIComponent(pair.slice(eq + 1).trim());
  }
  return { url, headers: parsed };
}

/** One data point: its attributes, its time, its value. */
export interface OtlpPoint {
  attributes: Record<string, string>;
  timeUnixNano: bigint;
  value: number;
}

/** One metric and its points: a gauge, or a counter sent as a cumulative monotonic sum. */
export interface OtlpMetric {
  name: string;
  unit?: string;
  kind: "gauge" | "counter";
  points: OtlpPoint[];
}

/** The metrics of one resource: one source, such as one database branch. */
export interface OtlpResource {
  attributes: Record<string, string>;
  metrics: OtlpMetric[];
}

/** OTLP's AGGREGATION_TEMPORALITY_CUMULATIVE. */
const CUMULATIVE = 2;

/** An `ExportMetricsServiceRequest` holding `resources`, all under one instrumentation scope. */
export function encodeMetricsRequest(
  resources: OtlpResource[],
  scope: string,
): Uint8Array<ArrayBuffer> {
  const request = new Writer();
  for (const resource of resources) {
    request.message(1, (resourceMetrics) => {
      resourceMetrics.message(1, (res) => keyValues(res, 1, resource.attributes));
      resourceMetrics.message(2, (scopeMetrics) => {
        scopeMetrics.message(1, (instrumentationScope) => instrumentationScope.string(1, scope));
        for (const metric of resource.metrics) {
          scopeMetrics.message(2, (m) => encodeMetric(m, metric));
        }
      });
    });
  }
  return request.bytes();
}

function encodeMetric(writer: Writer, metric: OtlpMetric) {
  writer.string(1, metric.name);
  if (metric.unit) writer.string(3, metric.unit);
  const points = (data: Writer) => {
    for (const point of metric.points) {
      data.message(1, (p) => {
        p.fixed64(3, point.timeUnixNano);
        p.double(4, point.value);
        keyValues(p, 7, point.attributes);
      });
    }
  };
  if (metric.kind === "gauge") {
    writer.message(5, points);
  } else {
    writer.message(7, (sum) => {
      points(sum);
      sum.varint(2, CUMULATIVE);
      sum.varint(3, 1);
    });
  }
}

/** `attributes` as repeated `KeyValue`s of string `AnyValue`s, under `field`. */
function keyValues(writer: Writer, field: number, attributes: Record<string, string>) {
  for (const [key, value] of Object.entries(attributes)) {
    writer.message(field, (kv) => {
      kv.string(1, key);
      kv.message(2, (anyValue) => anyValue.string(1, value));
    });
  }
}

/** Sends `resources` to `endpoint` in one request; fails unless the backend answers 2xx. */
export async function sendOtlpMetrics(
  endpoint: OtlpEndpoint,
  resources: OtlpResource[],
  scope: string,
  fetcher: typeof fetch,
): Promise<void> {
  const response = await fetcher(endpoint.url, {
    method: "POST",
    headers: { ...endpoint.headers, "content-type": "application/x-protobuf" },
    body: encodeMetricsRequest(resources, scope),
    signal: AbortSignal.timeout(10_000),
  });
  if (!response.ok) {
    throw new Error(`OTLP endpoint answered ${response.status}`);
  }
}

const encoder = new TextEncoder();

/** The protobuf wire format, as much of it as the messages above use. */
class Writer {
  private chunks: number[] = [];

  bytes(): Uint8Array<ArrayBuffer> {
    return Uint8Array.from(this.chunks);
  }

  private tag(field: number, wireType: number) {
    this.raw(BigInt((field << 3) | wireType));
  }

  private raw(value: bigint) {
    let rest = value;
    while (rest > 0x7fn) {
      this.chunks.push(Number((rest & 0x7fn) | 0x80n));
      rest >>= 7n;
    }
    this.chunks.push(Number(rest));
  }

  varint(field: number, value: number) {
    this.tag(field, 0);
    this.raw(BigInt(value));
  }

  fixed64(field: number, value: bigint) {
    this.tag(field, 1);
    const view = new DataView(new ArrayBuffer(8));
    view.setBigUint64(0, value, true);
    this.chunks.push(...new Uint8Array(view.buffer));
  }

  double(field: number, value: number) {
    this.tag(field, 1);
    const view = new DataView(new ArrayBuffer(8));
    view.setFloat64(0, value, true);
    this.chunks.push(...new Uint8Array(view.buffer));
  }

  string(field: number, value: string) {
    this.bytesField(field, encoder.encode(value));
  }

  message(field: number, build: (writer: Writer) => void) {
    const inner = new Writer();
    build(inner);
    this.bytesField(field, inner.bytes());
  }

  private bytesField(field: number, value: Uint8Array) {
    this.tag(field, 2);
    this.raw(BigInt(value.length));
    for (const byte of value) this.chunks.push(byte);
  }
}
