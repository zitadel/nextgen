import {
  createHash,
  createPrivateKey,
  generateKeyPairSync,
  randomBytes,
  sign,
  type KeyObject,
} from "node:crypto";

/** A passkey as a browser's virtual authenticator holds it. */
export interface VirtualCredential {
  credentialId: string;
  isResidentCredential: boolean;
  rpId?: string;
  userHandle?: string;
  /** The key as PKCS #8, base64. */
  privateKey: string;
  signCount: number;
}

/**
 * A software passkey: what a platform authenticator does, in Node, so a check
 * can register and use a passkey without a browser. It answers with `none`
 * attestation and sets user presence and user verification, as a phone or a
 * laptop with a fingerprint reader would. One instance holds the credentials
 * of one person.
 */
export class SoftwareAuthenticator {
  private readonly credentials: {
    id: Buffer;
    rpId: string;
    userHandle: string;
    key: KeyObject;
    counter: number;
  }[] = [];

  private readonly origin: string;

  constructor(origin: string) {
    this.origin = origin;
  }

  hasCredential(): boolean {
    return this.credentials.length > 0;
  }

  /** The passkeys, to put into a browser's virtual authenticator. */
  export(): VirtualCredential[] {
    return this.credentials.map(({ id, rpId, userHandle, key, counter }) => ({
      credentialId: id.toString("base64"),
      isResidentCredential: true,
      rpId,
      userHandle: Buffer.from(userHandle, "base64url").toString("base64"),
      privateKey: key.export({ format: "der", type: "pkcs8" }).toString("base64"),
      signCount: counter,
    }));
  }

  /** Hold what a browser's virtual authenticator holds, and nothing else. */
  import(held: readonly VirtualCredential[]): void {
    this.credentials.length = 0;
    for (const credential of held) {
      this.credentials.push({
        id: Buffer.from(credential.credentialId, "base64"),
        rpId: credential.rpId ?? new URL(this.origin).hostname,
        userHandle: Buffer.from(credential.userHandle ?? "", "base64").toString("base64url"),
        key: createPrivateKey({
          key: Buffer.from(credential.privateKey, "base64"),
          format: "der",
          type: "pkcs8",
        }),
        counter: credential.signCount,
      });
    }
  }

  /** `navigator.credentials.create()`, serialized as `<zl-passkey>` does. */
  create(options: Record<string, unknown>): Record<string, unknown> {
    const publicKey = unwrap(options);
    const rp = publicKey.rp as { id?: string } | undefined;
    const user = publicKey.user as { id: string };
    const rpId = rp?.id ?? new URL(this.origin).hostname;
    const { privateKey, publicKey: pub } = generateKeyPairSync("ec", { namedCurve: "P-256" });
    const jwk = pub.export({ format: "jwk" }) as { x: string; y: string };
    const id = randomBytes(16);
    const cose = cbor(
      new Map<number, unknown>([
        [1, 2],
        [3, -7],
        [-1, 1],
        [-2, Buffer.from(jwk.x, "base64url")],
        [-3, Buffer.from(jwk.y, "base64url")],
      ]),
    );
    const idLength = Buffer.alloc(2);
    idLength.writeUInt16BE(id.length);
    const authData = Buffer.concat([
      sha256(rpId),
      // UP | UV | BE | BS | AT: a synced platform passkey.
      Buffer.from([0x01 | 0x04 | 0x08 | 0x10 | 0x40]),
      Buffer.alloc(4),
      Buffer.alloc(16),
      idLength,
      id,
      cose,
    ]);
    const clientData = this.clientData("webauthn.create", String(publicKey.challenge));
    this.credentials.push({ id, rpId, userHandle: user.id, key: privateKey, counter: 0 });
    return {
      id: id.toString("base64url"),
      rawId: id.toString("base64url"),
      type: "public-key",
      authenticatorAttachment: "platform",
      response: {
        clientDataJSON: clientData.toString("base64url"),
        attestationObject: cbor(
          new Map<string, unknown>([
            ["fmt", "none"],
            ["attStmt", new Map()],
            ["authData", authData],
          ]),
        ).toString("base64url"),
      },
    };
  }

  /** `navigator.credentials.get()`, serialized as `<zl-passkey>` does. */
  get(options: Record<string, unknown>): Record<string, unknown> {
    const publicKey = unwrap(options);
    const allowed = ((publicKey.allowCredentials as { id: string }[] | undefined) ?? []).map(
      (credential) => credential.id,
    );
    const credential =
      this.credentials.find(
        (candidate) => allowed.length === 0 || allowed.includes(candidate.id.toString("base64url")),
      ) ?? undefined;
    if (!credential) {
      throw new Error("the person has no passkey the server asks for");
    }
    credential.counter += 1;
    const counter = Buffer.alloc(4);
    counter.writeUInt32BE(credential.counter);
    const authData = Buffer.concat([
      sha256(credential.rpId),
      Buffer.from([0x01 | 0x04 | 0x08 | 0x10]),
      counter,
    ]);
    const clientData = this.clientData("webauthn.get", String(publicKey.challenge));
    const signature = sign("sha256", Buffer.concat([authData, sha256(clientData)]), credential.key);
    return {
      id: credential.id.toString("base64url"),
      rawId: credential.id.toString("base64url"),
      type: "public-key",
      authenticatorAttachment: "platform",
      response: {
        clientDataJSON: clientData.toString("base64url"),
        authenticatorData: authData.toString("base64url"),
        signature: signature.toString("base64url"),
        userHandle: credential.userHandle,
      },
    };
  }

  private clientData(type: string, challenge: string): Buffer {
    return Buffer.from(
      JSON.stringify({ type, challenge, origin: this.origin, crossOrigin: false }),
    );
  }
}

function unwrap(options: Record<string, unknown>): Record<string, unknown> {
  return (options.publicKey as Record<string, unknown> | undefined) ?? options;
}

function sha256(data: string | Buffer): Buffer {
  return createHash("sha256").update(data).digest();
}

/** The subset of CBOR WebAuthn needs: ints, strings, byte strings, maps. */
function cbor(value: unknown): Buffer {
  if (typeof value === "number") {
    return value >= 0 ? head(0, value) : head(1, -1 - value);
  }
  if (typeof value === "string") {
    const bytes = Buffer.from(value, "utf8");
    return Buffer.concat([head(3, bytes.length), bytes]);
  }
  if (Buffer.isBuffer(value)) {
    return Buffer.concat([head(2, value.length), value]);
  }
  if (value instanceof Map) {
    const parts = [head(5, value.size)];
    for (const [key, entry] of value) {
      parts.push(cbor(key), cbor(entry));
    }
    return Buffer.concat(parts);
  }
  throw new Error(`cbor: unsupported value ${String(value)}`);
}

function head(major: number, length: number): Buffer {
  if (length < 24) {
    return Buffer.from([(major << 5) | length]);
  }
  if (length < 256) {
    return Buffer.from([(major << 5) | 24, length]);
  }
  const out = Buffer.alloc(3);
  out[0] = (major << 5) | 25;
  out.writeUInt16BE(length, 1);
  return out;
}
