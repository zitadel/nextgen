"""Build the PR-only variant from the same API sources as the native build.

The overlays intentionally fail on upstream drift. The native build, including
migration and seeding, never sees any of these substitutions.
"""
from pathlib import Path
import json
import os
import sys

lab = Path(__file__).resolve().parent
r = Path(os.environ["SOURCE"]) / "apps/api"
d = Path(sys.argv[1]).resolve()
d.mkdir(parents=True, exist_ok=True)
overlay = {}


def save(path, content):
    out = d / "src" / path
    out.parent.mkdir(parents=True, exist_ok=True)
    out.write_text(content)
    overlay[str(r / path)] = str(out)


def inject(path, source):
    save(path, (lab / source).read_text())


def edit(path, *pairs):
    text = (r / path).read_text()
    for before, after in pairs:
        if isinstance(before, tuple):
            start, end = before
            i = text.index(start)
            before = text[i:text.index(end, i)]
        if text.count(before) != 1:
            raise RuntimeError(f"Unexpected {path} layout at {before[:40]}")
        text = text.replace(before, after)
    save(path, text)


sqlite = '"github.com/zitadel/nextgen/internal/storage/dialect/sqlite"'
edit("internal/storage/dialect/all/all.go", ("_ " + sqlite, ""))
edit("cmd/server/server.go",
    (sqlite, ""),
    (("path := defaultSQLitePath(cfg.Server.DataDir)", "dialect, err := cfg.Database.Build()"),
     'return nil, fmt.Errorf("PostgreSQL required")\n}\n'),
    (("dataDir, err := defaultServerDataDir()", 'v.SetDefault("server.address"'), 'dataDir := "/tmp"\n'),
    (("if configPath != \"\" {\n\t\tv.SetConfigFile", "// Last, so a flag"),
     'v.SetConfigType("yaml")\nif err:=v.ReadConfig(strings.NewReader(WorkerConfig));err!=nil{return Config{},err}\n'),
    (("if err := ensureServerDataDir(cfg.Server.DataDir)", "if err := cfg.Validate()"), ""),
    (("httpServer := &http.Server{", "// startJobsEngine builds"),
     'return serveWorker(handler)\n}\n\n'),
    ("pinger.Start()", "// No periodic service ping in a request-scoped runtime."))
inject("internal/workerhost/host.go", "host.go.inc")
inject("cmd/server/worker.go", "handler.go.inc")
edit("cmd/cloud-launcher/main.go",
    (("func main() {","// errPrepareFailed"), """
func main() {
 if os.Getenv("VERCEL_ENV")!="preview" || os.Getenv("VERCEL_GIT_COMMIT_REF")!="cf:pr:4022" {return}
 if _, err:=render();err!=nil {server.FailWorker("configuration");return}
 server.StartWorker()
}
"""),
    (("if err := os.MkdirAll(dataDir", "configPath := filepath.Join(dataDir"), ""),
    (("if err := os.WriteFile(configPath", "for _, secret := range"), 'server.WorkerConfig=string(config)\n'))
edit("internal/storage/dialect/postgres/dialect.go",
     ("pgxPool, err := pgxpool.NewWithConfig", "if err:=configureWorker(p.Config);err!=nil{return nil,err}\npgxPool, err := pgxpool.NewWithConfig"),
     ("return newPool(pgxPool), nil", "workerPool=pgxPool\nreturn newPool(pgxPool),nil"))
inject("internal/storage/dialect/postgres/socket.go","socket.go.inc")
edit("internal/crypto/passwap.go",
    ("type PasswapHasher struct {","type PasswapHasher struct {\n workerProject *HasherConfig; workerConfig HashConfig"),
    ("type HasherFactory struct {","type HasherFactory struct {\n workerConfig HashConfig"),
    ("factory := &HasherFactory{","factory := &HasherFactory{workerConfig:*c,"),
    ("return &PasswapHasher{", "var project *HasherConfig;if f.defaultHasher!=nil{project=&cfg}\nreturn &PasswapHasher{workerConfig:f.workerConfig,workerProject:project,"),
    (("release, err := h.limiter.acquire(ctx, h.hashMemory)", "func (h *PasswapHasher) hash("),
     'return h.offload(ctx,"hash","",password)\n}\n'),
    (("release, err := h.limiter.acquire(ctx, h.verifyMemory(encoded))","// VerifyAndRehash checks"),
     '_,err:=h.offload(ctx,"verify",encoded,target);return err\n}\n\n'),
    (("// The rehash runs with this hasher", "// verifyMemory is"),
     'return h.offload(ctx,"upgrade",encoded,target)\n}\n\n'))
inject("internal/crypto/remote.go","remote.go.inc")

# Keep the instrumentation API. The SDK exporters are too expensive in this isolate.
z = "internal/instrumentation/zotel/"
for f in ["export_client.go", "logging.go", "meter.go", "resource.go", "span_kind_trace_sampler.go", "tracing.go"]:
    overlay[str(r / z / f)] = ""
metrics=(r/z/"metrics.go").read_text()
save(z+"metrics.go", "package zotel\n"+(lab/"telemetry.go.inc").read_text()+
     metrics[metrics.index("type MetricsConfig"):metrics.index("func NewOtelMetrics")] + (lab/"noop.go.inc").read_text())

(d / "overlay.json").write_text(json.dumps({"Replace": overlay}))
hash_target = r / "cmd/benchmark-hash/main.go"
(d / "native.json").write_text(json.dumps({"Replace": {str(hash_target): str(lab/"hash.go.inc"),
 str(hash_target.with_name("main_test.go")):str(lab/"hash_test.go.inc")}}))
