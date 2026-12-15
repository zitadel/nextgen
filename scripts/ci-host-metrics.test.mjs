import assert from "node:assert/strict";
import { test } from "vitest";

import {
  encodeRequest,
  gauges,
  parseLoadavg,
  parseMeminfo,
  parsePressure,
  parseStat,
  readCounters,
  resourceAttributes,
} from "./ci-host-metrics.mjs";

const stat = (user, idle, iowait, steal = 0) =>
  `cpu  ${user} 0 0 ${idle} ${iowait} 0 0 ${steal} 0 0\ncpu0 1 0 0 1 0 0 0 0 0 0\n`;
const meminfo = (totalKiB, availableKiB) =>
  `MemTotal:       ${totalKiB} kB\nMemFree:         1 kB\nMemAvailable:   ${availableKiB} kB\n`;
const pressure = (micros) =>
  `some avg10=0.00 avg60=0.00 avg300=0.00 total=${micros}\nfull avg10=0.00 avg60=0.00 avg300=0.00 total=0\n`;

function reader(files) {
  return (path) => files[path] ?? "";
}

test("parses the aggregate cpu line, leaving out the guest ticks", () => {
  assert.deepEqual(parseStat("cpu  10 1 2 30 4 1 1 3 5 5\n"), {
    total: 52,
    idle: 30,
    iowait: 4,
    steal: 3,
  });
  assert.throws(() => parseStat("intr 1\n"), /no aggregate cpu line/);
});

test("parses memory in bytes, pressure in microseconds and the load", () => {
  assert.deepEqual(parseMeminfo(meminfo(1000, 250)), { total: 1_024_000, available: 256_000 });
  assert.equal(parsePressure(pressure(123)), 123);
  assert.equal(parsePressure(""), undefined);
  assert.deepEqual(parseLoadavg("31.50 20.10 9.00 33/1200 4242\n"), { load1: 31.5, running: 33 });
});

test("turns two readings 5 s apart into shares of the interval", () => {
  const at = (files, ns) => readCounters(reader(files), () => ns);
  const prev = at(
    {
      "/proc/stat": stat(100, 100, 0),
      "/proc/meminfo": meminfo(1000, 600),
      "/proc/loadavg": "1.00 1.00 1.00 2/100 1\n",
      "/proc/pressure/cpu": pressure(0),
      "/proc/pressure/memory": pressure(0),
    },
    0n,
  );
  // 400 ticks: 300 busy, 60 idle, 40 waiting on I/O. CPU pressure for 2.5 of
  // the 5 s; no io pressure file on either side.
  const cur = at(
    {
      "/proc/stat": stat(400, 160, 40),
      "/proc/meminfo": meminfo(1000, 250),
      "/proc/loadavg": "12.00 5.00 2.00 9/120 2\n",
      "/proc/pressure/cpu": pressure(2_500_000),
      "/proc/pressure/memory": pressure(0),
    },
    5_000_000_000n,
  );
  assert.deepEqual(Object.fromEntries(gauges(prev, cur)), {
    "ci.host.cpu.utilization": 0.75,
    "ci.host.cpu.iowait": 0.1,
    "ci.host.cpu.steal": 0,
    "ci.host.memory.used": 768_000,
    "ci.host.memory.utilization": 0.75,
    "ci.host.load.1m": 12,
    "ci.host.procs.running": 9,
    "ci.host.cpu.pressure": 0.5,
    "ci.host.memory.pressure": 0,
  });
});

test("names the run from GitHub's variables and leaves out what is unset", () => {
  assert.deepEqual(
    resourceAttributes({ GITHUB_RUN_ID: "42", GITHUB_JOB: "full-pr", RUNNER_ARCH: "" }, 32),
    {
      "service.name": "ci-host-metrics",
      "build.host": "github-actions",
      "github.job": "full-pr",
      "github.run_id": "42",
      "host.cpu.count": 32,
    },
  );
});

test("encodes one gauge per metric name as OTLP protobuf", () => {
  const body = encodeRequest({ "github.run_id": "7" }, [
    { timeNanos: 1n, name: "ci.host.load.1m", value: 2 },
    { timeNanos: 2n, name: "ci.host.load.1m", value: 3 },
  ]);
  const point = (time, value) => {
    const buf = Buffer.alloc(18);
    buf[0] = 0x19; // time_unix_nano = 3, fixed64
    buf.writeBigUInt64LE(time, 1);
    buf[9] = 0x21; // as_double = 4, double
    buf.writeDoubleLE(value, 10);
    return Buffer.concat([Buffer.from([0x0a, 18]), buf]); // data_points = 1
  };
  const len = (tag, payload) => Buffer.concat([Buffer.from([tag, payload.length]), payload]);
  const str = (tag, s) => len(tag, Buffer.from(s));
  // The load has no unit, so the metric holds no unit field.
  const metric = len(
    0x12,
    Buffer.concat([
      str(0x0a, "ci.host.load.1m"),
      len(0x2a, Buffer.concat([point(1n, 2), point(2n, 3)])),
    ]),
  );
  const resource = len(
    0x0a,
    len(0x0a, Buffer.concat([str(0x0a, "github.run_id"), len(0x12, str(0x0a, "7"))])),
  );
  const scope = len(0x0a, str(0x0a, "zitadel/ci-host-metrics"));
  const expected = len(0x0a, Buffer.concat([resource, len(0x12, Buffer.concat([scope, metric]))]));
  assert.deepEqual(body, expected);
});
