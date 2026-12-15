import { describe, expect, it } from "vitest";

import { wordedError } from "@/cli/core/error-support";
import { responseFailure, UnavailableError } from "@/lib/backend";

const NETWORK_URL = "http://localhost:8080/idps";

describe("the CLI's advice on a backend failure", () => {
  describe("when the request got no usable response", () => {
    it.each([
      ["unreachable", "Check your connection and the server URL (ZITADEL_URL or --server)."],
      [
        "timeout",
        "The server accepted the connection but did not answer in time. Check that it is healthy, then retry.",
      ],
      [
        "unreadable",
        "The server answered, but its response could not be read. Check any proxy between you and the server, then retry.",
      ],
    ] as const)("advises on a %s request", (reason, hint) => {
      const err = new UnavailableError(`GET ${NETWORK_URL} failed`, {
        url: NETWORK_URL,
        why: reason,
      });

      expect(wordedError(err, "/work")).toMatchObject({ code: "E_NETWORK", hint });
    });
  });

  describe("when the server answers 404", () => {
    it("says the server and CLI are different versions for an unknown operation path", () => {
      const err = responseFailure(
        404,
        "http://localhost:8080/widgets",
        { code: "req.not_found", message: "No API operation matches this path." },
        "GET http://localhost:8080/widgets returned 404",
      );

      expect(wordedError(err, "/work")).toMatchObject({
        hint: expect.stringContaining("different versions"),
      });
    });

    it("adds no hint to a 404 the platform answered for a missing resource", () => {
      const err = responseFailure(
        404,
        "http://mock/schemas/sch_x?project_id=proj_1",
        { code: "schema.notfound", message: "schema not found", details: "sch_x" },
        "GET http://mock/schemas/sch_x?project_id=proj_1 returned 404",
      );

      expect(wordedError(err, "/work")).toMatchObject({ hint: undefined });
    });
  });

  describe("when the envelope blames fields", () => {
    const immutable = (body: unknown) => {
      return wordedError(
        responseFailure(400, "http://localhost:8140/idps?project_id=p", body, "Bad Request"),
        "/work",
      );
    };

    it("names them, as the server nests them", () => {
      const error = immutable({
        code: "idp.field_immutable",
        message: "identity provider connection: the field is fixed for the life of the connection",
        details: { details: { fields: ["oidc.issuer"] } },
      });

      expect(error).toMatchObject({ hint: "The server rejected this field: oidc.issuer." });
    });

    it("reads them without the extra wrapper too", () => {
      const error = immutable({ code: "idp.field_immutable", details: { fields: ["protocol"] } });

      expect(error).toMatchObject({ hint: "The server rejected this field: protocol." });
    });

    it("says fields, plural, when there is more than one", () => {
      const error = immutable({
        code: "idp.field_immutable",
        details: { details: { fields: ["protocol", "subject_claim"] } },
      });

      expect(error).toMatchObject({
        hint: "The server rejected these fields: protocol, subject_claim.",
      });
    });

    it("adds no hint when the envelope blames nothing", () => {
      expect(immutable({ code: "req.invalid", message: "nope" })).toMatchObject({
        hint: undefined,
      });
    });
  });

  describe("when the envelope reports endpoints missing", () => {
    const partial = (body: unknown) => {
      return wordedError(
        responseFailure(400, "http://localhost:8140/idps?project_id=p", body, "Bad Request"),
        "/work",
      );
    };

    it("names them, in the server's order, as the server nests them", () => {
      const error = partial({
        code: "idp.endpoints_partial",
        message: "identity provider connection: the endpoints are partially set",
        details: { details: { missing: ["jwks_uri", "userinfo_endpoint"] } },
      });

      expect(error).toMatchObject({
        hint: "The server reports these endpoints missing: jwks_uri, userinfo_endpoint.",
      });
    });

    it("says endpoint, singular, when one is missing", () => {
      const error = partial({
        code: "idp.endpoints_partial",
        details: { missing: ["token_endpoint"] },
      });

      expect(error).toMatchObject({
        hint: "The server reports this endpoint missing: token_endpoint.",
      });
    });

    it("keeps the blamed fields when an envelope lists both", () => {
      const error = partial({
        code: "req.invalid",
        details: { details: { fields: ["oidc.issuer"], missing: ["jwks_uri"] } },
      });

      expect(error).toMatchObject({
        hint: "The server rejected this field: oidc.issuer. The server reports this endpoint missing: jwks_uri.",
      });
    });
  });

  describe("when a release rejects its resources", () => {
    const rejected = (body: unknown) => {
      return wordedError(
        responseFailure(400, "http://localhost:8140/releases", body, "Bad Request"),
        "/work",
      );
    };

    it("names each resource's kind, handle and reason", () => {
      const error = rejected({
        code: "rel.invalid",
        message: "release: invalid",
        details: {
          resources: [
            {
              code: "sch.invalid_request",
              kind: "schema",
              handle: "human-user",
              message: 'schema designation invalid: "x-display" names unknown property "nickname"',
            },
            { kind: "flow", handle: "default-login", message: "step is broken" },
          ],
        },
      });

      expect(error).toMatchObject({
        hint: 'schema human-user: schema designation invalid: "x-display" names unknown property "nickname"; flow default-login: step is broken.',
      });
    });

    it("appends a flow's reason from the resource's own details", () => {
      const error = rejected({
        code: "rel.invalid",
        message: "release: invalid",
        details: {
          resources: [
            {
              code: "flowdef.invalid",
              kind: "flow",
              handle: "default-login",
              message: "flow definition: invalid",
              details: {
                details:
                  'step "register-password": on_success create_user requires "identifier" to be collected upstream',
              },
            },
          ],
        },
      });

      expect(error).toMatchObject({
        hint: 'flow default-login: flow definition: invalid: step "register-password": on_success create_user requires "identifier" to be collected upstream.',
      });
    });

    it("appends the fields a connection may not change", () => {
      const error = rejected({
        code: "rel.invalid",
        message: "release: invalid",
        details: {
          resources: [
            {
              code: "idp.field_immutable",
              kind: "idp",
              handle: "zitadel-cloud",
              message:
                "identity provider connection: the field is fixed for the life of the connection",
              details: { details: { fields: ["oidc.issuer"] } },
            },
          ],
        },
      });

      expect(error).toMatchObject({
        hint: "idp zitadel-cloud: identity provider connection: the field is fixed for the life of the connection: oidc.issuer.",
      });
    });

    it("appends the endpoints a connection left out", () => {
      const error = rejected({
        code: "rel.invalid",
        message: "release: invalid",
        details: {
          resources: [
            {
              code: "idp.endpoints_partial",
              kind: "idp",
              handle: "acme-sso",
              message: "identity provider connection: the endpoints are partially set",
              details: { details: { missing: ["jwks_uri", "token_endpoint"] } },
            },
          ],
        },
      });

      expect(error).toMatchObject({
        hint: "idp acme-sso: identity provider connection: the endpoints are partially set: jwks_uri, token_endpoint.",
      });
    });

    it("adds no hint when a resource has no message", () => {
      const error = rejected({ details: { resources: [{ kind: "schema", handle: "a" }] } });

      expect(error).toMatchObject({ hint: undefined });
    });
  });
});
