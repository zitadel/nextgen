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
    ('hd := js.Global().Get("ngHyper")\n','pgxbench.ObserveWire(ctx,cfg)\n  hd := js.Global().Get("ngHyper")\n'),
    ('err := conn.QueryRow(ctx,','guard := pgxbench.Start(ctx,"guard")\n   err := conn.QueryRow(pgxbench.GuardContext(ctx),'),
    ('pgx.QueryExecModeExec).Scan(&ok)','pgx.QueryExecModeExec).Scan(&ok)\n   pgxbench.End(guard,"guard")'),
    ('js.Global().Call("ngConnected")','pgxbench.Count(ctx,"ready",1)\n  js.Global().Call("ngConnected")')
])
change("handler.go.inc",[
    ("postgres.ResetWorkerPool()", 'js.Global().Call("ngPhase","handled")\n   postgres.ResetWorkerPool()\n   js.Global().Call("ngPhase","reset")')
])
change("worker.mjs",[
    ("  const timings = [];", """  const timings = [];
  const phases = {};
  let phaseStarted = Date.now();
  const phase = name => {
    const now = Date.now();
    phases[name] = now - phaseStarted;
    phaseStarted = now;
  };
  globalThis.ngPhase = phase;
  let reply;"""),
    ("    const { status, raw, data }", """    phase("before");
    const { status, raw, data }"""),
    ("    const output = new Headers();", """    phase("pack");
    const output = new Headers();"""),
    ('    return new Response([204, 205, 304]', '    reply = new Response([204, 205, 304]'),
    ('    await Promise.allSettled([...sockets]', '    phase("reply");\n    await Promise.allSettled([...sockets]'),
    ('    globalThis.ngHyper = null;', '''    phase("close");
    if (reply) reply.headers.set("X-Trial-Phases", JSON.stringify({...phases,pooled:pooled?1:0,cached:cached?1:0,sockets:sockets.size}));
    globalThis.ngPhase = undefined;
    globalThis.ngHyper = null;'''),
    ('ngConnected = undefined;\n  }\n}', 'ngConnected = undefined;\n  }\n  return reply;\n}')
])

change("cloudflare.config.ts",[
 ('{ HYPERDRIVE: bindings.hyperdrive({ id: release.experiment?.id }) }',
  '{ HYPERDRIVE: bindings.hyperdrive({ id: release.experiment?.id }), CACHED: bindings.hyperdrive({ id: "a317ff626f224005bba268b5f1e2fbaf" }) }')
])
change("worker.mjs",[
 ('const hd = pooled ? env.HYPERDRIVE : null;', '''const cached = pooled && req.headers.get("X-Trial-Cache") === "on";
  const hd = pooled ? (cached ? env.CACHED : env.HYPERDRIVE) : null;'''),
 ('delete headers["x-nextgen-database"];','''delete headers["x-nextgen-database"];
    delete headers["x-trial-cache"];''')
])
