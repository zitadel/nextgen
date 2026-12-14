"""Modify only the pinned controller copy in the trial runner."""
from pathlib import Path
lab=Path("wasm")
def change(name,pairs):
    p=lab/name
    t=p.read_text()
    for a,b in pairs:
        assert t.count(a)==1,(name,a)
        t=t.replace(a,b)
    p.write_text(t)
change("socket.go.inc",[
    ('"github.com/jackc/pgx/v5"','"github.com/jackc/pgx/v5"\n "github.com/zitadel/nextgen/internal/pgxbench"'),
    ('hd := workerhost.Host.Get("ngHyper")\n','pgxbench.ObserveWire(ctx,cfg)\n  hd := workerhost.Host.Get("ngHyper")\n'),
    ('err := conn.QueryRow(ctx,','guard := pgxbench.Start(ctx,"guard")\n   err := conn.QueryRow(pgxbench.GuardContext(ctx),'),
    ('pgx.QueryExecModeExec).Scan(&ok)','pgx.QueryExecModeExec).Scan(&ok)\n   pgxbench.End(guard,"guard")'),
    ('workerhost.Host.Call("ngConnected")','pgxbench.Count(ctx,"ready",1)\n  workerhost.Host.Call("ngConnected")')
])
change("handler.go.inc",[
    ("handler.ServeHTTP(rec, req)", 'handler.ServeHTTP(rec, req)\n   workerhost.Host.Call("ngPhase","handled")'),
    ("res := rec.Result()", 'workerhost.Host.Call("ngPhase","reset")\n   res := rec.Result()'),
])
change("worker.mjs",[
    ("  const timings = [`queue;dur=${wait}`];", """  const timings = [`queue;dur=${wait}`];
  const phases = {queue:wait};
  let phaseStarted = Date.now();
  const phase = name => {
    const now = Date.now();
    phases[name] = now - phaseStarted;
    phaseStarted = now;
  };
  host.ngPhase = phase;
  let reply;"""),
    ("    const { status, raw, data }", """    phase("before");
    const { status, raw, data }"""),
    ("    const output = new Headers();", """    phase("pack");
    const output = new Headers();"""),
    ('    return new Response([204, 205, 304]', '    reply = new Response([204, 205, 304]'),
    ('    if (!host.warm || !runtime.instance) {', '    phase("reply");\n    if (!host.warm || !runtime.instance) {'),
    ('    host.ngHyper = null;', '''    phase("close");
    if (reply) reply.headers.set("X-Trial-Phases", JSON.stringify({...phases,warm:Number(host.warm),pooled:pooled?1:0,sockets:sockets.size}));
    host.ngPhase = undefined;
    host.ngHyper = null;'''),
    ('ngConnected = undefined;\n  }\n}', 'ngConnected = undefined;\n  }\n  return reply;\n}')
])
