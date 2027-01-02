using System.Text.Json.Nodes;
namespace Zitadel.Auth.Tests;

public class SealerTest
{
    private static JsonObject CookieData => JsonNode.Parse("""
    {
      "cases": [
        {
          "plaintext": "{\"sub\":\"ada\"}",
          "purpose": "session",
          "sealed": "AUxfJC7N6y0tYWgcSb3-CcspwFhbIwjiGeFetuN_5oAxc0kdjppI1R66"
        },
        {
          "plaintext": "",
          "purpose": "attempt",
          "sealed": "AWZaYLthVHMP27S74jkmp2JMc15BfIuhVG2GCFo"
        }
      ],
      "secret": "0123456789abcdef0123456789abcdef",
      "names": {
        "session": "__Host-zitadel-session",
        "chunk": "__Host-zitadel-session.{1..9}",
        "attempt": "__Host-zitadel-attempt",
        "logout": "__Host-zitadel-logout"
      },
      "chunkSize": 4000,
      "maxChunks": 9,
      "loopbackDropsPrefix": true,
      "purposes": [
        "session",
        "session-id",
        "attempt",
        "logout",
        "renewal",
        "service-token",
        "mcp-question",
        "mcp-client",
        "dpop-nonce"
      ],
      "payloads": [
        {
          "name": "session",
          "purpose": "session",
          "now": 1700000000,
          "sealed": "AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV",
          "json": {
            "id": "s1",
            "user_id": "ada",
            "server_session_id": "z1",
            "team": "acme",
            "auth_time": 1700000000,
            "acr": "mfa",
            "amr": [
              "pwd",
              "mfa"
            ],
            "claims": {
              "sub": "ada"
            },
            "tokens": {
              "access_token": "access-1",
              "expires_at": 1700003600,
              "refresh_token": "refresh-1",
              "id_token": "id-1"
            },
            "resources": {
              "https://api.example.com": {
                "access_token": "access-1",
                "expires_at": 1700003600,
                "refresh_token": "refresh-1",
                "id_token": "id-1"
              }
            },
            "created_at": 1700000000,
            "last_used": 1700000000
          }
        },
        {
          "name": "login attempts",
          "purpose": "attempt",
          "now": 1700000000,
          "sealed": "ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX",
          "json": [
            {
              "state": "state-1",
              "nonce": "nonce-1",
              "verifier": "verifier-1",
              "return_to": "/home",
              "scopes": ["openid", "offline_access"],
              "created_at": 1700000000,
              "team": "acme",
              "assurance": {
                "mfa": true,
                "maxAgeSeconds": 300,
                "acrValues": [
                  "mfa"
                ]
              }
            }
          ]
        }
      ]
    }
    """)!.AsObject();

    [Fact]
    public void OpensTheValueSealedForEachPurpose()
    {
        var file = CookieData;
        var sealer = new ZitadelSealer([ZitadelSecret.From(file["secret"].Text())]);
        foreach (var (at, one) in file["cases"]!.AsArray().Index())
        {
            Assert.Equal(one!["plaintext"].Text(), sealer.Open(one["purpose"].Text(), one["sealed"].Text()));
        }
    }

    private static ZitadelSecret Secret(char letter) => ZitadelSecret.From(new string(letter, 32));

    [Fact]
    public void RefusesTheSecretsThatAreEmptyOrShort()
    {
        Support.Field("secrets", () => new ZitadelSealer([]));
        Support.Field("secrets", () => new ZitadelSealer([ZitadelSecret.From("short")]));
    }

    [Fact]
    public void OpensWhatItSealedAlsoAfterANewFirstSecret()
    {
        var value = new ZitadelSealer([Secret('a')]).Seal("session", "text");
        Assert.Equal("text", new ZitadelSealer([Secret('b'), Secret('a')]).Open("session", value));
    }

    [Fact]
    public void RefusesAChangeAnotherPurposeAnotherSecretAndJunk()
    {
        var sealer = new ZitadelSealer([Secret('a')]);
        var value = sealer.Seal("session", "text");
        var changed = value[..^2] + (value.EndsWith("AA", StringComparison.Ordinal) ? "BB" : "AA");
        Assert.Null(sealer.Open("session", changed));
        Assert.Null(sealer.Open("attempt", value));
        Assert.Null(new ZitadelSealer([Secret('c')]).Open("session", value));
        Assert.Null(sealer.Open("session", "%%"));
    }
}
