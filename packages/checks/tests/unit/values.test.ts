import { createHash, createPublicKey, pbkdf2Sync, verify } from "node:crypto";

import { describe, expect, it } from "vitest";

import { SoftwareAuthenticator } from "../../src/authenticator";
import type { SchemaProperty } from "../../src/configuration";
import { solveSignupPow } from "../../src/pow";
import {
  Persona,
  attributesOf,
  fieldFor,
  generate,
  knowing,
  lengthFor,
  makePassword,
  valueAt,
  type LengthBounds,
} from "../../src/values";

describe("attributes by path", () => {
  it("puts a value where its path says, beside what is there", () => {
    const attributes = attributesOf([
      ["name", "Ada"],
      ["account.email", "ada@example.com"],
      ["account.contact.phone", "+41"],
    ]);

    expect(attributes).toEqual({
      name: "Ada",
      account: { email: "ada@example.com", contact: { phone: "+41" } },
    });
    expect(valueAt(attributes, "account.contact.phone")).toBe("+41");
    expect(valueAt(attributes, "account.address.city")).toBeUndefined();
    expect(valueAt({ account: null }, "account.email")).toBeUndefined();
  });
});

describe("a property named like something every object has", () => {
  it("stays the user's own, and changes no other object", () => {
    const attributes = attributesOf([
      ["__proto__.admin", true],
      ["constructor.prototype.admin", true],
    ]);
    expect(({} as Record<string, unknown>).admin).toBeUndefined();
    expect(JSON.stringify(attributes)).toBe(
      '{"__proto__":{"admin":true},"constructor":{"prototype":{"admin":true}}}',
    );
  });
});

describe("generate", () => {
  const persona = { email: "ada@outcome.example.com", tag: "00ff00ff00" };

  it("answers what the field's rules allow", () => {
    expect(
      generate({ name: "plan", type: "select", validation: { enum: ["free", "pro"] } }, persona),
    ).toBe("free");
    expect(
      generate({ name: "terms", type: "checkbox", validation: { const: true } }, persona),
    ).toBe(true);
    expect(generate({ name: "email", type: "email" }, persona)).toBe(persona.email);
    expect(
      String(
        generate(
          { name: "nick", type: "text", validation: { min_length: 20, max_length: 25 } },
          persona,
        ),
      ),
    ).toHaveLength(20);
  });

  it("answers what a schema's property allows, also one that holds others", () => {
    const answer = (definition: SchemaProperty) => generate(fieldFor("it", definition), persona);

    expect(answer({ type: ["null", "integer"] })).toBeGreaterThan(0);
    expect(answer({ type: "object", properties: { terms: { type: "boolean" } } })).toEqual({
      terms: true,
    });
    expect(answer({ type: "object" })).toEqual({});
    expect(answer({ type: "array", items: { type: "string", enum: ["a"] } })).toEqual(["a"]);
    expect(answer({ type: "array" })).toEqual([]);
    expect(answer({ type: "array", minItems: 1 })).toEqual([expect.any(String)]);
  });

  it("answers everything an object has to hold, also one in a list", () => {
    const name: SchemaProperty = { type: "string" };
    const level: SchemaProperty = { type: "integer", minimum: 1, maximum: 5 };
    const language = { type: "object", properties: { note: name, name, level } };
    const answer = (definition: SchemaProperty) =>
      generate(fieldFor("it", definition), persona) as Record<string, unknown>[];
    const known = { name: expect.any(String), level: expect.any(Number) };

    expect(answer({ ...language, required: ["name", "level"] })).toEqual(known);
    // Nothing says which one it needs, so one of them has to do.
    expect(answer(language)).toEqual({ note: expect.any(String) });

    const items = { ...language, required: ["name", "level"] };
    expect(answer({ type: "array", items })).toEqual([known]);
    expect(answer({ items })).toEqual([known]);
    const three = answer({ type: "array", minItems: 3, items });
    expect(three).toEqual([known, known, known]);
    expect(new Set(three.map((each) => each.name)).size).toBe(3);
    const picks = { type: "array", minItems: 2, items: { type: "string", enum: ["a", "b", "c"] } };
    expect(answer(picks)).toEqual(["a", "b"]);
    const emails = answer({
      type: "array",
      minItems: 2,
      items: { type: "string", format: "email" },
    });
    expect(new Set(emails).size).toBe(2);
  });

  it.each([
    ["date", /^\d{4}-\d\d-\d\d$/],
    ["date-time", /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$/],
    ["time", /^\d\d:\d\d:\d\dZ$/],
    ["duration", /^P\d+D$/],
    ["uri", /^https:\/\//],
    ["iri-reference", /^https:\/\//],
    ["uuid", /^[\da-f]{8}(-[\da-f]{4}){3}-[\da-f]{12}$/],
    ["idn-email", /@/],
    ["hostname", /^[a-z\d.-]+$/],
    ["ipv4", /^\d+(\.\d+){3}$/],
    ["ipv6", /^[\da-f:]+$/],
    ["json-pointer", /^\//],
    ["relative-json-pointer", /^\d+\//],
  ])("answers a property of the format %s with one", (format, looks) => {
    const definition = { type: "string", format };
    expect(generate(fieldFor("it", definition), persona)).toMatch(looks);
    // The same where a step says the format and calls the field a text.
    expect(generate({ name: "it", type: "text", validation: { format } }, persona)).toMatch(looks);
  });

  it("gives no two people the same answer where one may have to be the only one with it", () => {
    const nick = { name: "nick", type: "text" };
    const formats = ["uuid", "uri", "email"].map((format) => ({ ...nick, validation: { format } }));
    const short = { ...nick, validation: { max_length: 6 } };
    const types = ["tel", "url"].map((type) => ({ ...nick, type }));
    for (const field of [nick, short, ...formats, ...types]) {
      const answers = Array.from({ length: 20 }, () => new Persona("p").valueFor(field));
      expect(new Set(answers).size, JSON.stringify(field)).toBe(20);
    }
    expect(String(new Persona("p").valueFor(short))).toHaveLength(6);
  });

  it.each<[SchemaProperty, (value: number) => boolean]>([
    [{ type: "integer" }, (value) => value > 0],
    [{ type: "integer", minimum: 18, maximum: 35 }, (value) => value >= 18 && value <= 35],
    [{ type: "integer", exclusiveMinimum: 18, exclusiveMaximum: 20 }, (value) => value === 19],
    [{ type: "integer", maximum: 5 }, (value) => value > 0 && value <= 5],
    [{ type: "integer", maximum: -5 }, (value) => value <= -5],
    [{ type: "integer", minimum: 100, multipleOf: 25 }, (value) => value % 25 === 0],
    [{ type: "integer", multipleOf: 1.5, maximum: 4 }, (value) => value === 3],
    [{ type: "number", minimum: 0.1, maximum: 0.9 }, (value) => value > 0.1 && value < 0.9],
    [{ type: "number", exclusiveMinimum: 0, maximum: 0.3, multipleOf: 0.1 }, (value) => value > 0],
  ])("answers a number within its limits: %j", (definition, holds) => {
    const { minimum = -Infinity, maximum = Infinity, multipleOf } = definition;
    for (let time = 0; time < 50; time += 1) {
      const value = new Persona("p").valueFor(fieldFor("age", definition)) as number;
      expect(value).toSatisfy(holds);
      expect(value).toBeGreaterThanOrEqual(minimum);
      expect(value).toBeLessThanOrEqual(maximum);
      if (definition.type === "integer") {
        expect(Number.isInteger(value)).toBe(true);
      }
      if (multipleOf) {
        expect(value / multipleOf).toBeCloseTo(Math.round(value / multipleOf), 9);
      }
    }
  });

  it("knows the limits of a number that a step does not tell", () => {
    const step = { name: "age", type: "text", required: true };
    const age = { type: "integer", minimum: 18, maximum: 35 };

    expect(generate(knowing(step, age), persona)).toSatisfy(
      (value: number) => value >= 18 && value <= 35,
    );
    expect(knowing(step, undefined)).toEqual(step);
    expect(knowing(step, { type: "string" })).toEqual(step);
  });

  it.each<[LengthBounds | undefined, RegExp]>([
    [undefined, /^before-password-[\da-f]{10}@outcome\.example\.com$/],
    [{ max: 40 }, /^before-password-[\da-f]{10}@example\.com$/],
    [{ max: 33 }, /^before-password-[\da-f]{10}@a\.test$/],
    [{ max: 24 }, /^[a-z\d]+-[\da-f]{10}@a\.test$/],
    [{ max: 17 }, /^[\da-f]{10}@a\.test$/],
    [{ min: 60 }, /^x+before-password-[\da-f]{10}@outcome\.example\.com$/],
  ])("gives somebody an address as long as it may be: %j", (email, looks) => {
    const person = new Persona("before-password", { email });
    expect(person.email).toMatch(looks);
    expect(person.email.length).toBeLessThanOrEqual(email?.max ?? 64);
    expect(person.email.length).toBeGreaterThanOrEqual(email?.min ?? 0);
  });

  it("goes by the narrowest of the properties one value ends up in", () => {
    expect(lengthFor([])).toEqual({ min: 0, max: Infinity });
    expect(lengthFor([{ maxLength: 40, minLength: 3 }, undefined, { maxLength: 32 }])).toEqual({
      min: 3,
      max: 32,
    });
  });

  it.each(["uri", "iri-reference", "hostname", "json-pointer"])(
    "answers a property of the format %s with one as long as it may be",
    (format) => {
      const short = generate(fieldFor("it", { format, maxLength: 26 }), persona);
      const long = generate(fieldFor("it", { format, minLength: 50 }), persona);
      expect(String(short).length).toBeLessThanOrEqual(26);
      expect(String(short)).toContain(persona.tag);
      expect(String(long)).toHaveLength(50);
    },
  );

  it("gives a persona the same answer each time a step asks", () => {
    const person = new Persona("p");
    const field = { name: "company", type: "text" };
    expect(person.valueFor(field)).toBe(person.valueFor(field));
    const password = { name: "x-auth-methods#password", type: "password" };
    expect(person.valueFor(password)).toBe(person.valueFor(password));
  });

  it("makes a password as long as the step demands, or exactly that long", () => {
    const strict = {
      name: "x-auth-methods#password",
      type: "password",
      validation: { min_length: 40 },
    };
    expect(String(new Persona("long").valueFor(strict)).length).toBeGreaterThanOrEqual(40);
    expect(new Persona("short", { shortestPassword: true }).valueFor(strict)).toHaveLength(40);
    expect(makePassword({ min: 15 }, true)).toMatch(
      /^(?=.*[A-Z])(?=.*[a-z])(?=.*\d)(?=.*[^A-Za-z0-9]).{15}$/,
    );
  });

  it.each([
    { min: 15, max: 20, length: 20 },
    { min: 16, max: 16, length: 16 },
    { max: 12, length: 12 },
    // No made-up password is longer than 64, whether or not the policy says so.
    { min: 62, length: 64 },
    { min: 15, max: Infinity, length: 22 },
  ])("makes no password longer than it may be: $min to $max", ({ length, ...bounds }) => {
    expect(makePassword(bounds, false)).toHaveLength(length);
    const step = {
      name: "x-auth-methods#password",
      type: "password",
      validation: { min_length: bounds.min, max_length: bounds.max },
    };
    expect(new Persona("p").valueFor(step)).toHaveLength(length);
  });
});

describe("solveSignupPow", () => {
  it("finds the counter the server picked", async () => {
    const salt = "00112233445566778899aabbccddeeff";
    const nonce = "ffeeddccbbaa99887766554433221100";
    const input = Buffer.alloc(20);
    Buffer.from(nonce, "hex").copy(input);
    input.writeUInt32BE(7, 16);
    const derived = pbkdf2Sync(input, Buffer.from(salt, "hex"), 5000, 32, "sha256");
    const proof = await solveSignupPow({
      protocol: "zitadel_pow_poc_v1",
      challenge_id: "ch_1",
      profile_id: "pbkdf2_sha256_5000_l1",
      salt,
      nonce,
      key_prefix: derived.subarray(0, 16).toString("hex"),
      expires_at: new Date(Date.now() + 60_000).toISOString(),
    });
    expect(JSON.parse(proof)).toEqual({
      protocol: "zitadel_pow_poc_v1",
      challenge_id: "ch_1",
      derived_key: derived.toString("hex"),
    });
  });

  it("stops when its signal is aborted", async () => {
    const controller = new AbortController();
    controller.abort(new Error("cancelled"));
    await expect(
      solveSignupPow(
        {
          protocol: "zitadel_pow_poc_v1",
          challenge_id: "ch_1",
          profile_id: "pbkdf2_sha256_5000_l1",
          salt: "00112233445566778899aabbccddeeff",
          nonce: "ffeeddccbbaa99887766554433221100",
          key_prefix: "ffffffffffffffffffffffffffffffff",
          expires_at: new Date(Date.now() + 60_000).toISOString(),
        },
        controller.signal,
      ),
    ).rejects.toThrow("cancelled");
  });
});

describe("SoftwareAuthenticator", () => {
  it("signs an assertion over authenticator data and the client data hash", () => {
    const authenticator = new SoftwareAuthenticator("http://localhost:3000");
    const created = authenticator.create({
      publicKey: { challenge: "c1", rp: { id: "localhost" }, user: { id: "dXNlcg" } },
    }) as { id: string; response: { attestationObject: string } };
    expect(authenticator.hasCredential()).toBe(true);

    const asserted = authenticator.get({
      publicKey: { challenge: "c2", allowCredentials: [{ id: created.id }] },
    }) as {
      response: {
        authenticatorData: string;
        clientDataJSON: string;
        signature: string;
        userHandle: string;
      };
    };
    const { authenticatorData, clientDataJSON, signature, userHandle } = asserted.response;
    expect(userHandle).toBe("dXNlcg");
    expect(JSON.parse(Buffer.from(clientDataJSON, "base64url").toString())).toMatchObject({
      type: "webauthn.get",
      challenge: "c2",
      origin: "http://localhost:3000",
    });
    // The COSE key sits at the end of the attested data: x and y are the
    // two 32-byte strings after their 0x58 0x20 headers.
    const attestation = Buffer.from(created.response.attestationObject, "base64url");
    const y = attestation.subarray(attestation.length - 32);
    const x = attestation.subarray(attestation.length - 32 - 3 - 32, attestation.length - 32 - 3);
    const key = createPublicKey({
      key: { kty: "EC", crv: "P-256", x: x.toString("base64url"), y: y.toString("base64url") },
      format: "jwk",
    });
    const data = Buffer.from(authenticatorData, "base64url");
    const clientHash = createHash("sha256")
      .update(Buffer.from(clientDataJSON, "base64url"))
      .digest();
    expect(
      verify("sha256", Buffer.concat([data, clientHash]), key, Buffer.from(signature, "base64url")),
    ).toBe(true);
  });

  it("carries its passkeys into a browser and back", () => {
    const mine = new SoftwareAuthenticator("http://localhost:3000");
    const { id } = mine.create({
      publicKey: { challenge: "c1", rp: { id: "localhost" }, user: { id: "dXNlcg" } },
    }) as { id: string };
    const held = mine.export().map((passkey) => ({ ...passkey, signCount: 7 }));

    const other = new SoftwareAuthenticator("http://localhost:3000");
    other.import(held);

    expect(held).toMatchObject([
      { credentialId: Buffer.from(id, "base64url").toString("base64"), rpId: "localhost" },
    ]);
    expect(other.export()).toEqual(held);
    const asserted = other.get({ publicKey: { challenge: "c2" } }) as {
      id: string;
      response: { userHandle: string };
    };
    expect(asserted).toMatchObject({ id, response: { userHandle: "dXNlcg" } });

    other.import([]);
    expect(other.hasCredential()).toBe(false);
  });
});
