import {
  ZitadelAudience,
  ZitadelClientId,
  ZitadelIdpId,
  ZitadelIssuer,
  ZitadelKeyId,
  ZitadelProjectId,
  ZitadelResourceUrl,
  ZitadelRole,
  ZitadelScope,
  ZitadelServerSessionId,
  ZitadelSessionId,
  ZitadelTeamId,
  ZitadelUserId,
} from "../../src/identifier/identifier.ts";

describe("ResourceURLAudienceKeepsText", () => {
  describe("ZitadelResourceUrl", () => {
    it.each([
      "https://acme.zitadel.cloud",
      "https://acme.zitadel.cloud/",
      "http://localhost:8080",
      "http://127.0.0.1",
      "http://[::1]:1",
    ])("keeps the text of %s", (value) => {
      expect(ZitadelResourceUrl.from(value)).toBe(value);
    });

    it.each([
      ["https://a.example:443", "https://a.example"],
      ["https://a.example:443/mcp", "https://a.example/mcp"],
      ["HTTPS://A.example:443/Mcp", "HTTPS://A.example/Mcp"],
      ["http://localhost:80/", "http://localhost/"],
      ["http://[::1]:80", "http://[::1]"],
      ["https://a.example:80", "https://a.example:80"],
      ["https://a.example:4430", "https://a.example:4430"],
      ["https://a.example/x:443", "https://a.example/x:443"],
    ])("writes %s as %s", (value, written) => {
      expect(ZitadelResourceUrl.from(value)).toBe(written);
    });

    it.each([
      "",
      "acme.zitadel.cloud",
      "http://example.com",
      " https://a.example",
      "https://a.example#f",
    ])("refuses %s", (value) => {
      expect(() => ZitadelResourceUrl.from(value)).toThrow("config_invalid (resourceUrl)");
    });
  });

  describe.each([
    ["issuer", ZitadelIssuer],
    ["resourceUrl", ZitadelResourceUrl],
  ])("user info in %s", (field, type) => {
    it.each(["https://user:s3cret@a.example", "https://user@a.example/x", "https://@a.example"])(
      "refuses %s",
      (value) => {
        expect(() => type.from(value)).toThrow(
          expect.objectContaining({ message: `config_invalid (${field})` }),
        );
      },
    );

    it("keeps an at sign in the path", () => {
      expect(type.from("https://a.example/@x")).toBe("https://a.example/@x");
    });
  });

  it("keeps the slash as an audience", () => {
    const address = ZitadelResourceUrl.from("https://api.example.com/");
    expect(ZitadelAudience.from(address)).toBe("https://api.example.com/");
  });
});

describe("StringsAndFromRoundTrip", () => {
  describe("ZitadelAudience", () => {
    it("keeps the text", () => {
      expect(ZitadelAudience.from("abc/")).toBe("abc/");
    });

    it("refuses an invalid value", () => {
      expect(() => ZitadelAudience.from("")).toThrow("config_invalid (audience)");
    });
  });

  describe("ZitadelClientId", () => {
    it("keeps the text", () => {
      expect(ZitadelClientId.from("abc/")).toBe("abc/");
    });

    it("refuses an invalid value", () => {
      expect(() => ZitadelClientId.from("")).toThrow("config_invalid (clientId)");
    });
  });

  describe("ZitadelIssuer", () => {
    it.each([
      "https://acme.zitadel.cloud",
      "https://acme.zitadel.cloud/",
      "http://localhost:8080",
      "http://127.0.0.1",
      "http://[::1]:1",
    ])("keeps the text of %s", (value) => {
      expect(ZitadelIssuer.from(value)).toBe(value);
    });

    it.each([
      "",
      "acme.zitadel.cloud",
      "http://example.com",
      " https://a.example",
      "https://a.example#f",
    ])("refuses %s", (value) => {
      expect(() => ZitadelIssuer.from(value)).toThrow("config_invalid (issuer)");
    });
  });

  describe("ZitadelKeyId", () => {
    it("keeps the text", () => {
      expect(ZitadelKeyId.from("abc/")).toBe("abc/");
    });

    it("refuses an invalid value", () => {
      expect(() => ZitadelKeyId.from("")).toThrow("config_invalid (keyId)");
    });
  });

  describe("ZitadelProjectId", () => {
    it("keeps the text", () => {
      expect(ZitadelProjectId.from("abc/")).toBe("abc/");
    });

    it("refuses an invalid value", () => {
      expect(() => ZitadelProjectId.from("")).toThrow("config_invalid (projectId)");
    });
  });

  describe("ZitadelRole", () => {
    it("keeps the text", () => {
      const value = ZitadelRole.from("abc/");
      expect(String(value)).toBe("abc/");
      expect(value.equals(ZitadelRole.from("abc/"))).toBe(true);
      expect(value.equals(ZitadelRole.from("abc"))).toBe(false);
      expect(JSON.stringify(value)).toBe('"abc/"');
    });

    it("refuses an invalid value", () => {
      expect(() => ZitadelRole.from("")).toThrow("config_invalid (role)");
    });
  });

  describe("ZitadelScope", () => {
    it("keeps the text", () => {
      const value = ZitadelScope.from("abc/");
      expect(String(value)).toBe("abc/");
      expect(value.equals(ZitadelScope.from("abc/"))).toBe(true);
      expect(value.equals(ZitadelScope.from("abc"))).toBe(false);
      expect(JSON.stringify(value)).toBe('"abc/"');
    });

    it("refuses an invalid value", () => {
      expect(() => ZitadelScope.from("")).toThrow("config_invalid (scope)");
      expect(() => ZitadelScope.from("a b")).toThrow("config_invalid");
    });
  });

  describe("ZitadelServerSessionId", () => {
    it("keeps the text", () => {
      expect(ZitadelServerSessionId.from("abc/")).toBe("abc/");
    });

    it("refuses an invalid value", () => {
      expect(() => ZitadelServerSessionId.from("")).toThrow("config_invalid (serverSessionId)");
    });
  });

  describe("ZitadelSessionId", () => {
    it("keeps the text", () => {
      expect(ZitadelSessionId.from("abc/")).toBe("abc/");
    });

    it("refuses an invalid value", () => {
      expect(() => ZitadelSessionId.from("")).toThrow("config_invalid (sessionId)");
    });
  });

  describe("ZitadelTeamId", () => {
    it("keeps the text", () => {
      expect(ZitadelTeamId.from("abc/")).toBe("abc/");
    });

    it("refuses an invalid value", () => {
      expect(() => ZitadelTeamId.from("")).toThrow("config_invalid (teamId)");
    });
  });

  describe("ZitadelUserId", () => {
    it("keeps the text", () => {
      expect(ZitadelUserId.from("abc/")).toBe("abc/");
    });

    it("refuses an invalid value", () => {
      expect(() => ZitadelUserId.from("")).toThrow("config_invalid (userId)");
    });
  });

  describe("ZitadelIdpId", () => {
    it("keeps the text", () => {
      expect(ZitadelIdpId.from("123")).toBe("123");
    });

    it("refuses an invalid value", () => {
      expect(() => ZitadelIdpId.from("")).toThrow("config_invalid (idpId)");
    });
  });

  it("writes back the scopes that it read", () => {
    expect(["a", "b"].map((one) => ZitadelScope.from(one)).map(String)).toEqual(["a", "b"]);
  });
});
