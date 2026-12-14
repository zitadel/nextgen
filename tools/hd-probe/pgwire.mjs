// Minimal PostgreSQL wire client for the probe. Native TLS (startTls),
// SCRAM-SHA-256 with WebCrypto, extended protocol like pgx's exec mode.
const enc = new TextEncoder();
const dec = new TextDecoder();

function msg(type, ...parts) {
  const body = concat(parts);
  const out = new Uint8Array(body.length + (type ? 5 : 4));
  const dv = new DataView(out.buffer);
  let o = 0;
  if (type) out[o++] = type.charCodeAt(0);
  dv.setInt32(o, body.length + 4);
  out.set(body, o + 4);
  return out;
}
function concat(parts) {
  const len = parts.reduce((n, p) => n + p.length, 0);
  const out = new Uint8Array(len);
  let o = 0;
  for (const p of parts) {
    out.set(p, o);
    o += p.length;
  }
  return out;
}
const cstr = (s) => enc.encode(s + "\0");
const i16 = (n) => new Uint8Array([(n >> 8) & 255, n & 255]);
const i32 = (n) => {
  const b = new Uint8Array(4);
  new DataView(b.buffer).setInt32(0, n);
  return b;
};
const b64 = (u8) => btoa(String.fromCharCode(...u8));
const unb64 = (s) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));

class Reader {
  constructor(r) {
    this.r = r;
    this.buf = new Uint8Array(0);
  }
  async need(n) {
    while (this.buf.length < n) {
      const { done, value } = await this.r.read();
      if (done) throw Error("connection closed");
      this.buf = concat([this.buf, value]);
    }
  }
  async byte() {
    await this.need(1);
    const b = this.buf[0];
    this.buf = this.buf.subarray(1);
    return b;
  }
  async message() {
    await this.need(5);
    const type = String.fromCharCode(this.buf[0]);
    const len = new DataView(this.buf.buffer, this.buf.byteOffset + 1, 4).getInt32(0);
    await this.need(1 + len);
    const body = this.buf.slice(5, 1 + len);
    this.buf = this.buf.subarray(1 + len);
    return { type, body };
  }
}

function errorText(body) {
  const f = {};
  let o = 0;
  while (body[o]) {
    const k = String.fromCharCode(body[o++]);
    const e = body.indexOf(0, o);
    f[k] = dec.decode(body.subarray(o, e));
    o = e + 1;
  }
  return `${f.S ?? ""} ${f.C ?? ""} ${f.M ?? ""}`.trim();
}

async function hmac(key, data) {
  const k = await crypto.subtle.importKey("raw", key, { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  return new Uint8Array(await crypto.subtle.sign("HMAC", k, typeof data === "string" ? enc.encode(data) : data));
}

export class Wire {
  // open: async () => {socket}; tls: hostname for native TLS after SSLRequest, or null.
  static async connect({ open, tls, user, password, database }) {
    const t = { start: Date.now() };
    let socket = await open(!!tls);
    await socket.opened;
    t.tcp = Date.now() - t.start;
    if (tls) {
      const w = socket.writable.getWriter();
      await w.write(msg(null, i32(80877103)));
      const r = socket.readable.getReader();
      const answer = (await r.read()).value;
      r.releaseLock();
      w.releaseLock();
      if (!answer || answer[0] !== 0x53) throw Error("server refused TLS");
      const s = Date.now();
      socket = socket.startTls({ expectedServerHostname: tls });
      await socket.opened;
      t.tls = Date.now() - s;
    }
    const c = new Wire(socket);
    const s = Date.now();
    await c.write(
      msg(null, i32(196608), cstr("user"), cstr(user), cstr("database"), cstr(database),
        cstr("application_name"), cstr("hd-probe"), new Uint8Array([0])),
    );
    c.params = {};
    c.auth = "none";
    let scramMs = 0;
    let first, nonce;
    for (;;) {
      const m = await c.r.message();
      if (m.type === "E") throw Error(errorText(m.body));
      if (m.type === "R") {
        const code = new DataView(m.body.buffer, m.body.byteOffset).getInt32(0);
        if (code === 0) continue;
        if (code === 3) {
          c.auth = "cleartext";
          await c.write(msg("p", cstr(password)));
        } else if (code === 5) {
          throw Error("md5 auth not supported by probe");
        } else if (code === 10) {
          c.auth = "scram-sha-256";
          nonce = b64(crypto.getRandomValues(new Uint8Array(18)));
          first = `n=,r=${nonce}`;
          const data = enc.encode(`n,,${first}`);
          await c.write(msg("p", cstr("SCRAM-SHA-256"), i32(data.length), data));
        } else if (code === 11) {
          const server = dec.decode(m.body.subarray(4));
          const a = Object.fromEntries(server.split(",").map((p) => [p[0], p.slice(2)]));
          if (!a.r.startsWith(nonce)) throw Error("bad SCRAM nonce");
          const k0 = Date.now();
          const pk = await crypto.subtle.importKey("raw", enc.encode(password), "PBKDF2", false, ["deriveBits"]);
          const salted = new Uint8Array(
            await crypto.subtle.deriveBits({ name: "PBKDF2", hash: "SHA-256", salt: unb64(a.s), iterations: Number(a.i) }, pk, 256),
          );
          const clientKey = await hmac(salted, "Client Key");
          const stored = new Uint8Array(await crypto.subtle.digest("SHA-256", clientKey));
          const without = `c=biws,r=${a.r}`;
          const sig = await hmac(stored, `${first},${server},${without}`);
          const proof = clientKey.map((b, i) => b ^ sig[i]);
          scramMs = Date.now() - k0;
          c.scramIterations = Number(a.i);
          await c.write(msg("p", enc.encode(`${without},p=${b64(proof)}`)));
        } else if (code === 12) {
          // server signature; not verified in a latency probe
        } else throw Error(`auth code ${code}`);
      } else if (m.type === "S") {
        const z = m.body.indexOf(0);
        c.params[dec.decode(m.body.subarray(0, z))] = dec.decode(m.body.subarray(z + 1, m.body.length - 1));
      } else if (m.type === "Z") break;
    }
    t.auth = Date.now() - s;
    t.scram = scramMs;
    t.total = Date.now() - t.start;
    c.timing = t;
    return c;
  }

  constructor(socket) {
    this.socket = socket;
    this.w = socket.writable.getWriter();
    this.r = new Reader(socket.readable.getReader());
  }
  write(b) {
    return this.w.write(b);
  }
  async drain() {
    let rows = 0;
    let err;
    for (;;) {
      const m = await this.r.message();
      if (m.type === "D") rows++;
      else if (m.type === "E") err = errorText(m.body);
      else if (m.type === "Z") break;
    }
    if (err) throw Error(err);
    return rows;
  }
  // One flush: Parse(unnamed) Bind Describe(portal) Execute Sync, as pgx exec mode.
  async extended(sql, value) {
    const v = enc.encode(String(value));
    await this.write(
      concat([
        msg("P", cstr(""), cstr(sql), i16(1), i32(20)),
        msg("B", cstr(""), cstr(""), i16(0), i16(1), i32(v.length), v, i16(0)),
        msg("D", enc.encode("P"), cstr("")),
        msg("E", cstr(""), i32(0)),
        msg("S"),
      ]),
    );
    return this.drain();
  }
  async simple(sql) {
    await this.write(msg("Q", cstr(sql)));
    return this.drain();
  }
  async close() {
    try {
      await this.write(msg("X"));
    } catch {}
    try {
      await this.socket.close();
    } catch {}
  }
}
