using System.IO.Compression;
using System.Security.Cryptography;
using System.Text;
using System.Text.Json.Nodes;
namespace Zitadel.Auth.Tests;

public class JoseTest
{
    private static readonly RSA Rsa = RSA.Create(2048);
    private static readonly ECDiffieHellman Ec = ECDiffieHellman.Create(ECCurve.NamedCurves.nistP256);
    private static readonly string Weak = TestKeys.WeakPem();
    private static readonly JsonObject JweData = BuildJwe();

    private static TestKeys.Jwe Oaep(string header) => new("RSA-OAEP-256", "A256GCM", _ => header) { Rsa = Rsa };

    private static string Protected(string algorithm, string encryption) => $$"""{"alg":"{{algorithm}}","enc":"{{encryption}}"}""";

    private static TestKeys.Jwe Agreement(string algorithm, string encryption, Func<ECDiffieHellman, string> members) =>
        new(algorithm, encryption, ephemeral => $$"""{"alg":"{{algorithm}}","enc":"{{encryption}}"{{members(ephemeral!)}}}""") { Ec = Ec };

    private static TestKeys.Jwe Wrapping(Func<ECDiffieHellman, string> members) => Agreement("ECDH-ES+A256KW", "A256GCM", members);

    private static TestKeys.Jwe ChangedKey(Action<JsonObject> change) => Wrapping(ephemeral =>
    {
        var jwk = TestKeys.EcJwk(ephemeral);
        change(jwk);
        return $",\"epk\":{jwk.ToJsonString()}";
    });

    private static string Flipped(string token, int part)
    {
        var parts = token.Split('.');
        var bytes = System.Buffers.Text.Base64Url.DecodeFromChars(parts[part]);
        bytes[^1] ^= 1;
        parts[part] = System.Buffers.Text.Base64Url.EncodeToString(bytes);
        return string.Join('.', parts);
    }

    private static string UnusedBits(string token)
    {
        const string alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";
        return token[..^1] + alphabet[alphabet.IndexOf(token[^1]) + 1];
    }

    private static byte[] Deflated(string text)
    {
        using var output = new MemoryStream();
        using (var deflate = new DeflateStream(output, CompressionMode.Compress, true))
        {
            deflate.Write(Encoding.UTF8.GetBytes(text));
        }
        return output.ToArray();
    }

    private static JsonObject BuildJwe()
    {
        var cases = new JsonArray();
        void Add(string name, string token, string? plaintext = null, string? key = null) =>
            cases.Add(new JsonObject { ["name"] = name, ["key"] = key, ["token"] = token, ["plaintext"] = plaintext });
        var plain = Protected("RSA-OAEP-256", "A256GCM");
        var open = Oaep(plain).Seal();
        static string Key(ECDiffieHellman ephemeral) => $",\"epk\":{TestKeys.EcJwk(ephemeral).ToJsonString()}";
        var broken = Oaep(plain).Seal().Split('.');
        broken[3] = broken[3][..2] + "\n" + broken[3][2..];
        var four = Oaep(plain).Seal();

        Add("RSA-OAEP-256 with A256GCM", open, "hello");
        Add("RSA-OAEP-256 with A128CBC-HS256",
            new TestKeys.Jwe("RSA-OAEP-256", "A128CBC-HS256", _ => Protected("RSA-OAEP-256", "A128CBC-HS256")) { Rsa = Rsa }.Seal());
        Add("changed", Flipped(open, 4));
        Add("RSA1_5", new TestKeys.Jwe("RSA1_5", "A256GCM", _ => Protected("RSA1_5", "A256GCM")) { Rsa = Rsa }.Seal());
        Add("not encrypted", "a.b.c");
        Add("ECDH-ES+A256KW with A256GCM", Wrapping(Key).Seal(), "hello", "ec");
        Add("ECDH-ES without key wrap", Agreement("ECDH-ES", "A256GCM", Key).Seal(), key: "ec");
        Add("ECDH-ES+A256KW with A128GCM", (Agreement("ECDH-ES+A256KW", "A128GCM", Key) with { ContentKey = 16 }).Seal(), key: "ec");
        Add("apu and apv", (Wrapping(e => Key(e) +
                $",\"apu\":\"{System.Buffers.Text.Base64Url.EncodeToString("sender"u8)}\",\"apv\":\"{System.Buffers.Text.Base64Url.EncodeToString("receiver"u8)}\"")
            with
        { Apu = "sender"u8.ToArray(), Apv = "receiver"u8.ToArray() }).Seal(), "hello", "ec");
        Add("white space around the token", "\n " + Oaep(plain).Seal() + " \r\n", "hello");
        Add("crit that is null", Oaep("""{"alg":"RSA-OAEP-256","enc":"A256GCM","crit":null}""").Seal());
        Add("crit that names a header", Oaep("""{"alg":"RSA-OAEP-256","enc":"A256GCM","crit":["x"],"x":1}""").Seal());
        Add("zip", (Oaep("""{"alg":"RSA-OAEP-256","enc":"A256GCM","zip":"DEF"}""") with { Plaintext = Deflated("hello") }).Seal());
        Add("zip that is null", Oaep("""{"alg":"RSA-OAEP-256","enc":"A256GCM","zip":null}""").Seal());
        Add("tag of 12 bytes", (Oaep(plain) with { Tag = 12 }).Seal());
        Add("initial value of 16 bytes", (Oaep(plain) with { InitialValue = 16 }).Seal());
        Add("content key of 16 bytes", (Oaep(plain) with { ContentKey = 16 }).Seal());
        Add("alg in lower case", Oaep(Protected("rsa-oaep-256", "A256GCM")).Seal());
        Add("enc in upper case", Oaep("""{"alg":"RSA-OAEP-256","ENC":"A256GCM"}""").Seal());
        Add("four parts", four[..four.LastIndexOf('.')]);
        Add("six parts", Oaep(plain).Seal() + ".AAAA");
        Add("header that is a list", Oaep("[]").Seal());
        Add("padding", Oaep(plain).Seal() + "==");
        Add("line break in a part", string.Join('.', broken));
        Add("unused bits set", UnusedBits(Oaep(plain).Seal()));
        Add("RSA algorithm for an EC key", Oaep(plain).Seal(), key: "ec");
        Add("EC algorithm for an RSA key", Wrapping(Key).Seal());
        Add("epk that is missing", Wrapping(_ => "").Seal(), key: "ec");
        Add("epk of another key type", ChangedKey(jwk => jwk["kty"] = "RSA").Seal(), key: "ec");
        Add("epk that names another curve", ChangedKey(jwk => jwk["crv"] = "P-384").Seal(), key: "ec");
        Add("epk on P-384", Wrapping(_ =>
        {
            using var other = ECDiffieHellman.Create(ECCurve.NamedCurves.nistP384);
            return Key(other);
        }).Seal(), key: "ec");
        Add("epk with a private member", ChangedKeyWithPrivateMember().Seal(), key: "ec");
        Add("epk with a coordinate that is a list", ChangedKey(jwk => jwk["x"] = new JsonArray(jwk["x"].Text())).Seal(), key: "ec");
        Add("epk that is not on the curve", ChangedKey(jwk => jwk["y"] = "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE").Seal(), key: "ec");
        Add("wrapped key changed", Flipped(Wrapping(Key).Seal(), 1), key: "ec");
        Add("apu that is a number", Wrapping(e => Key(e) + ",\"apu\":1").Seal(), key: "ec");
        Add("apu that is not base64url", Wrapping(e => Key(e) + ",\"apu\":\"!\"").Seal(), key: "ec");
        return new JsonObject { ["cases"] = cases };
    }

    private static TestKeys.Jwe ChangedKeyWithPrivateMember() => Wrapping(ephemeral =>
    {
        var jwk = TestKeys.EcJwk(ephemeral);
        jwk["d"] = System.Buffers.Text.Base64Url.EncodeToString(ephemeral.ExportParameters(true).D);
        return $",\"epk\":{jwk.ToJsonString()}";
    });

    private static JsonObject ThumbprintData => JsonNode.Parse("""
    {
      "cases": [
        {
          "jwk": {
            "kty": "RSA",
            "n": "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw",
            "e": "AQAB",
            "alg": "RS256",
            "kid": "2011-04-29"
          },
          "thumbprint": "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs"
        }
      ]
    }
    """)!.AsObject();

    private static JsonObject JwtData => WithPrivateMember(JsonNode.Parse("""
    {
      "audience": "https://api.example.com",
      "cases": [
        {
          "name": "RS256",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.dF_RCsb9ruJ5Aj-meCDa8dxo9uGU7VmxoHP69U3M5Oi5_OvwzT6qKX_NOnW8c5pVeXICSvMEQsyd89gSPJwh7UL8Q6KOuYfLe8AZVoHKZPYjcjKao4raCyrIZKLD75_hwI8TNuewzxWZWIHBAafGcjjuzm7RmRcKHuHpP9QrjLHX4YGQkNLBRrc6Xspxnsf0Uk5npnQdoOT2dAUNHmVcqgjSpImcT85W1011Ei5gxwHbfjVuo7RpeV6YwNqzerx4hvlYFiADYfce86uBm0-_XK8I3cSR4CCCJf6AncaG8rZuQTvqrMJVfChrZc7WT_diw2GfGhHgikQMa1QvFhEpeg",
          "error": null
        },
        {
          "name": "ES256",
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLTEiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.tK695EuLDt43C_WLGFkudOYUlmKdQKeni8w-yZ7hw2l1_sg20c24rQXixoVzfXG-uVF0ZR6uFZs3pV8v5MXLFQ",
          "error": null
        },
        {
          "name": "v4 type JWT",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.MHaHi5OB-pOhWsTM3lJ0t-soiusMvyVDYJWuMnUh_yzRf-5MtVV78DqfvGB4cvsI3CMQqXSPOycXvC0s6LUAk7Ob8DOr1H9VlXxOaTMokRFf46yje4MeTxNRzh9oMfd0cxBnQ-TztDfjRDGxWMdelXNT1LIjJOYW8fDVmWlLUyXehjgeo_HNZ-TEXMtlnDNL9WIvUv_4KH_nnHC55kTtBKjzPm_xUlS_1xSC_Islhp8vQPBe_eCLIRUWPSwZbbGsObxGHufJkRSpPfuVg6GVDVj-UPad4HflxQ55jjCykVlkWXCnksWSQHQ0FeiAhvIQrDn7oQDIGLU9Ti1pli6-Fw",
          "error": null
        },
        {
          "name": "expired",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTI4MDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.mn0vLDaWdEL8naotS4qekD9qADaJcs6KmYV57RMAmLw7BeEFp8vKOHOcgLD-aBalxTmGsEyjiIqZsAHrUrQjo7dyVj1_y6FuvIEOIqqHHAe96N0k_lj7fhKWWMcEJdX5NQYrsEWsigqScQ-0-h4ecLGZrpro2xoVQ9m6tfgxnsUxHS8mDvVnfKreEH58DNKcavoNOIZ3PYYaYZM5nbpRUAthw88iIGe4WXWpyBL0vmrpKFSg40-KSQqquJSfeqY3HNDJEpIqni_1BsBEFnA4EuZjWsG5j4PaCv3A7pwdXmFTYGnB66wFYe_6f6ZJYf93H9tf__fQgmwgS69_6HlNug",
          "error": "token_expired"
        },
        {
          "name": "not yet valid",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwibmJmIjoxODAwMDAzNjAwLCJzdWIiOiJhZGEifQ.Gc235ZhxkDAE9x2YtudtROajqx-OxV5Jl7ASWRsU2h-utEdCyBguMtl7wFuPxf4z5UauPRBhFsaOAfu3D38YtFaAZ0njI0j61uq_PC6f5_E1a8laeYAXsnZZHdufgRVMFeBZyUDfzGKg4P07oiXKGgFcUM5fe93EISrJZ1W-IhVJNMEoYs-GL7vX4Bh6BClifL8Ur9_syB8pan4LqAcbkL4HgZ4LWXKpBy_W3o-NwtKmqfJtnbGRNnOrXKiX2gEnR2823ForaEzlDEOISgMM-G0nqWREherhglREr9rf6D2jx0DiXcxIXKZ4Y0v-p0JOWaiQE8jLDJaW8B85_u66qQ",
          "error": "token_invalid"
        },
        {
          "name": "changed claims",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiZXZlIn0.dF_RCsb9ruJ5Aj-meCDa8dxo9uGU7VmxoHP69U3M5Oi5_OvwzT6qKX_NOnW8c5pVeXICSvMEQsyd89gSPJwh7UL8Q6KOuYfLe8AZVoHKZPYjcjKao4raCyrIZKLD75_hwI8TNuewzxWZWIHBAafGcjjuzm7RmRcKHuHpP9QrjLHX4YGQkNLBRrc6Xspxnsf0Uk5npnQdoOT2dAUNHmVcqgjSpImcT85W1011Ei5gxwHbfjVuo7RpeV6YwNqzerx4hvlYFiADYfce86uBm0-_XK8I3cSR4CCCJf6AncaG8rZuQTvqrMJVfChrZc7WT_diw2GfGhHgikQMa1QvFhEpeg",
          "error": "token_invalid"
        },
        {
          "name": "wrong key",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.RoPTK5Fc_tjRyB3S1vJtKbqC4DYQNelZqjcs5fCwMVmfwykXOBQw406BZmGQgHFWKeuRJGycwV3PjoiCzL5myGmuNtfHuudN-hvNRflrtHbFgHbF0hPSBj2oFZM7hwQnsQYNaWhhKIQgvAZEQErKDXcHSydEapzp5Pa-ArnmQ_LBLezoxVVxqVI_jr22Gt666v489H9P4wpZZ_NtjbSmMmJL9t0vPLhmPArQeQTOJX4kZ49XRgcdTxx2kRQweBzfC6FFQ7knLGzcgIw73J9JmzuKxzpS_AQD75Oh-FG0khQzA2cmBUxFnFNqD-RzvrUfXlmw5_GhwGZnieAxo6lJdA",
          "error": "token_invalid"
        },
        {
          "name": "wrong issuer",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZXZpbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.dR4KE7nRf_88Rw9K_FyRr_v0Tq07kZ-hlT9F8cYcT0dvDTJUK7MIomz1YImQHsq1KiDzm7AzOK1kq6yKDUpZrNMChxoMyF3XVarCu0t3owYzoREug94BDw_s1udPPalmXwG9MzDuuSbkyd-TS-KlYa8wP8DPOiOcvvxkqbK8hvkh6cT-p2Qv4n0cPIl8I-U3k9NP1MrFDK4OsXHQtxfb8XEjBI3cprs1c5-4OeJKjAbv_lx49LBQibesRBCDbaogQWSNzlhr79dP17i7KvY6s0GnEIXshpzwtd0lnBVgv3wISPSLUfsLKaBim4O0UlTGeBybj1u14DBA3SPw2Sx7Cg",
          "error": "token_invalid"
        },
        {
          "name": "wrong audience",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOiJodHRwczovL290aGVyLmV4YW1wbGUuY29tIiwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.ZI4_56ZwlmiTgBdAWi778Y9uWZkRO7BOIO2sf_UE0ln_PhAOf5vpts4VnqqB8oVKPgF4wZjjEElQzW_TiOFj47VVAVMw_OAXYfRkqXGh6pnfBWD9h3bm2X4LaR8-Fy-n8-9yN5f-RI7D73cu5Ji8X6yPO2fRnE9SEJEz7t7y6kKHfdy2IToSbjFswx9okZBE1t7z5UZ0GHWib-7esvGUb5onENIoHkmXXBZ4raK2xgH4olzf0YiBbHMsAQLdtsYjYRbs55tmoiF7TB0YAViH7RP1oF_EnoKkhah7v9gORapLnujIhjRHzNsqA0AmIvYmGWfxYDaKgNipud33BDBZdg",
          "error": "token_invalid"
        },
        {
          "name": "ID token",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwibm9uY2UiOiJuIiwic3ViIjoiYWRhIn0.FQawvjFLXzVt8smtuzDYN_2inY_iF2BdsefqC9JhDCpW_9BuAu8gM_4oe_Hy0zeU_IfhfyfStbLbEoBuLAyxriOzOd0_tfTkRJPJrg_8nPw_IurIdkFlnZ3heohQhGQArLaa5zV2LxPUtk197u4FGZr7FHSHVSkzgxPaGWXAC2ydJgWfu8nPe-TnTOLjJeKqQJaFxBNVl_QakIUwJeDQLZcsxMJzZ1P3DQ5-oA7tsi2q2JoAw87TnLkB728uk7PsfIvDLFPcBVotAtsuKdCTKYl_VdJ8JyzsQaq0qT57XjMMLcEwjSU4gIiwbM0WLBPIYhbuxJJqh4koDkWh4K-ytQ",
          "error": "token_invalid"
        },
        {
          "name": "logout token",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.JbxWkjk2GVvhaUCTN9-Q_wHaL8zlUsllTxLVmwy4f6EAVKwVCXfa9cVvMFDItEX7hwCrTGKNd9cvyA4T0lP0KU1TZ6lufFmm9W6DfYsVYjCfqx0JJCQaBvEG9hyuPPQ5NrPoyaDPmr2FupZB5J4SyJ-YH6_LvAuGXawh0iKPoCGa_BtPm43MAt0_P5P7InlHvfzMrMSIN7JU5uK9feKGOQeOP5mBYFZ1uzaKh0Fu-NBgoPErNRotoUiFa-xacGy_OlzKwgCUmvLKZm5Rz9bEcebfKrw0oa4Ahlj7oQ09vW1qxfKCrp1HqiDgMOwvDcuAu13bQcjo2jPaR6N1Zea-RQ",
          "error": "token_invalid"
        },
        {
          "name": "no algorithm",
          "token": "eyJhbGciOiJub25lIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.",
          "error": "token_invalid"
        },
        {
          "name": "public key as HMAC secret",
          "token": "eyJhbGciOiJIUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.ffSXO6NGN1XBd5Cs8c4fmehcjLOrmtrUrV-JsGek-N4",
          "error": "token_invalid"
        },
        {
          "name": "not a token",
          "token": "abc",
          "error": "token_invalid"
        },
        {
          "name": "strict baseline",
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.nTbk9OOnYJ0jvnurSd3BYrRGI61N-sP8nogFGkOI8KGjooSMLnDOKPlHmrS1OFIQQliKSk2Do9wK5GfVMyuSSQ",
          "error": null
        },
        {
          "name": "crit that is null",
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCIsImNyaXQiOm51bGx9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0._7Y4Zpe8JQPZ4Ua6XYroX3u46ErH-dpTsSyaDpXXwgemo7HIASzjy7ste7IETnad_nU4qcdv9oD-4gE6pIn9ow",
          "error": "token_invalid"
        },
        {
          "name": "alg in upper case",
          "token": "eyJraWQiOiJlYy1zdHJpY3QiLCJ0eXAiOiJhdCtqd3QiLCJBTEciOiJFUzI1NiJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.YjKLn4WZ9D8GTr7xCWthDsOvtHkW4shrOHDVLyiWN84I_bUc6RvTqOD_mHkTFEkHwMctjWSp_zu75mTZ7buGHQ",
          "error": "token_invalid"
        },
        {
          "name": "padded signature",
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.hWsYmI6d-aUwV_wSQKSTNWtAyFVNggwuDljhf3FEh_kvrIYv336xi5NfYcs_bSJYJUjV2zH-O2k1zb-hEe4wZg==",
          "error": "token_invalid"
        },
        {
          "name": "line break in the signature",
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.hgQutUrKo8DjL3ZmUmYrtm1A5vrfjm6X2N8uKGZVZE4l3WFnftLBihjjbz__whzumVl5HJOPdtA9HeM_ix\n1DzQ",
          "error": "token_invalid"
        },
        {
          "name": "unused bits set in the signature",
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.IZDec89YGD9efmUXcDGW42Yq11DJT8IrTBPeseWNvpOfsUZSqdlAPzmZBuOtUwYts3i7RhneSM6O7C83X19wzh",
          "error": "token_invalid"
        },
        {
          "name": "nbf that is a string",
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjoiMSJ9.ai_Mp53Vp0dKbk3J-svsXbPkANhlzycjKaOP590ccefczk0LnUw1e4AtpO5HL-fcV-N3mhk8K-kRt2gtQNOHTg",
          "error": "token_invalid"
        },
        {
          "name": "iat that is a string",
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOiIxIiwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiajEiLCJzdWIiOiJhZGEifQ.Y8v0SgabviJGbwrT8L2o77Fk2frM26G4TMMjsudvOisagCJRshvfOx05-VF1oqnAZsvghvsH4Z0MbQwoL67IGQ",
          "error": "token_invalid"
        },
        {
          "name": "four parts",
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.9GIx-ICZJ8PZNoUtQ4ClkHauDu08fXcE8uR1WS4FgY8QtSX1-FloEKzkJkt8OotEr_cEY4jlXZg6rlJgNLNVgw.AAAA",
          "error": "token_invalid"
        },
        {
          "name": "nbf that is null",
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjpudWxsfQ.zt24t0awf7F7X248ABsg-RRnGo4iNUyVjo4FwgYimkEwny_tApvTXLzzWb5Gbd3t3H4N66yepjX7ZhMFrdeW8Q",
          "error": "token_invalid"
        },
        {
          "name": "PS256",
          "token": "eyJhbGciOiJQUzI1NiIsImtpZCI6InJzYS1wc3MiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.i8akhCCTddl1ifs9SQUK_nIvtMOFn0LlBip1ekHBA-ukf8c0S1PSRQnN8aVxzBBywcgniYJnMfpOUkmfyxtJvVGGl9tZc8_qzPr275h9BYs9DL9zQhoJowRzIWTcYrQjvXxuW9813TPYcN2jeSfHB4L5hO-B1AoIkThf6lDekwKD6FimoUxXGlS2NkHhIJrEIak9-UOfSqPMtr-1MDHHJFxlkn-Qjnx3h4C0tyGUPVy4PwzL5MSkp19K7PT2sTEQqdgXVmMP52Z_a30sklQ_OGV60X5Wjh29vms7XZaXh2MDYdOkFZIYd6ATIU9YrWS1d-xYIrxcgdFqPnTmKVECfQ",
          "error": null
        },
        {
          "name": "exp that is too large",
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxZSszMDAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiajEiLCJzdWIiOiJhZGEifQ.91Ns8FrXv02ExlWq6jzseuDzrQ6dmgQU3uNnIJC3YRqQ2bfsSP0jOKjXb-_dmyyX3jj4in3cyZXw0lBlQLnRtw",
          "error": "token_invalid"
        },
        {
          "name": "nbf that is too large",
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjoxMDAwMDAwMDAwMDAwMDAwMDAwMH0.YI1pswdm4FW0eXmFs7FsiNl95QKGpm5Ysmq5tFVAPgpsaZU4-kmvP77ZPSoIUnk-np89HquKtnW5VeeDZOCzgw",
          "error": "token_invalid"
        },
        {
          "name": "byte order mark before the claims",
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.77u_eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.HHctSmqGc7HX3JbE_hzanaFmpLoA8viY9v7oGWj1ULVJb1CksXDTk1Ph7cgRdy2EuoGHqQiWg_tUvH_fuhTyNA",
          "error": "token_invalid"
        },
        {
          "name": "claims that are not UTF-8",
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwieCI6Iv8ifQ.Npk5xOu3W7LwfY1KgdoGxwiR-cmlnaCo_XgJwMJDAmAj9I3wvAJVGMDbacZDEx9elWAiYrGUxdUwOhWzNqXwsA",
          "error": "token_invalid"
        }
      ],
      "issuer": "https://zitadel.example.com",
      "jwks": {
        "keys": [
          {
            "use": "sig",
            "kty": "RSA",
            "kid": "rsa-1",
            "alg": "RS256",
            "n": "nf7y-_42UTIBM4EsjFew0fAJaHSI0zBXZoQVJI7jA73YHN_n3PwTE4y-I0qbNwW4fskPVMd_E5CYYvewjo5bMekwhMru-4Sr0UsSTB1KCTmJFaQj9iGwo1q1QK1J-78LjBx2pYfLEKoANiTqbeB5jctAJTXXrJR6dQ2G_Z9RidYGw95qoPOTf6aXOWI1LM7Runk0nYaB5c2SG1k3zAVNwNZzf1tSCF0HRenlMgPwCqyJ9SMZBptJQ7mmu__5IyfcdeHzd8ghiEDXUk0LORidBnBlP4DCm20uglhl1x9YDc_bC_1JDEvVzvicXtLbPKMCD0TFdtS_2rYFx5pnytiT6Q",
            "e": "AQAB"
          },
          {
            "use": "sig",
            "kty": "EC",
            "kid": "ec-1",
            "crv": "P-256",
            "alg": "ES256",
            "x": "DB39wf8werXn6Yahl3T5FmjUe6EJwF3y628cx3TqfOM",
            "y": "sSIig7XdNunVc1l-ok3zhfTzWg5gr-Uvl4qnP-PBOzM"
          },
          {
            "kty": "EC",
            "x": "tXGKNghAtNU_Bo7WnaYnWhtyHK_KNw_vj8oBF2SGsQw",
            "y": "RW4Ty--PcMd2HgXU9a1lLjvlA_DAqizbj5lhxIDFi0A",
            "crv": "P-256",
            "kid": "ec-strict",
            "alg": "ES256",
            "use": "sig"
          },
          {
            "kty": "RSA",
            "n": "xogdEgqp_-mAuiv-uFZIHTyxulbtlF-YwisC7yRliTFR2SbwEWO0YUcBL4H5a7OhLXpbPbMprPirsOUiDC6yLqxyQqS1MktmVImkBFhCASlmcpJ1MlPEnNzlRnmueMIy0qZUSEpEjdpv58ZovnoxXTNdOvL4Xm-jxIgWrL7dFWoEsZPOGbkQy4nMgyeeGJ1k5Ioq7VmCZjXOwuR222V1buat0ZIsVxvJRC5e7lu4ZkFOA1Z8lwi5Aa5WtzZJg0c8nqX79ov3sUruEF10O1xgE9VsA26_WtFYFHdyje_AoHc_Dezga3scUvQndZtzFfArKTImVRF8iEzgVeaynOlllw",
            "e": "AQAB",
            "kid": "rsa-pss",
            "alg": "PS256",
            "use": "sig"
          }
        ]
      },
      "now": 1800000000,
      "refusedKeys": [
        {
          "name": "private member"
        },
        {
          "name": "coordinates of the wrong length",
          "jwk": {
            "kty": "EC",
            "x": "NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxww",
            "y": "4W_E7oZatcQ4JP1lF9GjK6l0fHQ5NLW1NvP7Iy3cq9vY",
            "crv": "P-256"
          },
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.D7w5vWkOWi80pRcarfqBjvbH6zeoIzyj9mEzTlBWueoA5asuo_Ne1DLQ6p1j2E1OA66HaofmDA3HDPDJj0gNGg"
        },
        {
          "name": "padded coordinate",
          "jwk": {
            "kty": "EC",
            "x": "NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxw-E=",
            "y": "b8Tuhlq1xDgk_WUX0aMrqXR8dDk0tbU28_sjLdyr29g",
            "crv": "P-256"
          },
          "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.D7w5vWkOWi80pRcarfqBjvbH6zeoIzyj9mEzTlBWueoA5asuo_Ne1DLQ6p1j2E1OA66HaofmDA3HDPDJj0gNGg"
        },
        {
          "name": "RSA exponent of one",
          "jwk": {
            "kty": "RSA",
            "n": "prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw",
            "e": "AQ"
          },
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.AAH_____________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________ADAxMA0GCWCGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRDGwXJSWqFuPg"
        },
        {
          "name": "RSA exponent that is even",
          "jwk": {
            "kty": "RSA",
            "n": "prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw",
            "e": "BA"
          },
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.AAH_____________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________ADAxMA0GCWCGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRDGwXJSWqFuPg"
        }
      ]
    }
    """)!.AsObject());

    private static JsonObject WithPrivateMember(JsonObject file)
    {
        using var key = ECDsa.Create(ECCurve.NamedCurves.nistP256);
        var jwk = TestKeys.EcJwk(key);
        jwk["d"] = System.Buffers.Text.Base64Url.EncodeToString(key.ExportParameters(true).D);
        var token = TestKeys.Sign(key,
            """{"alg":"ES256","kid":"refused","typ":"at+jwt"}""",
            """{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}""");
        var one = file["refusedKeys"]!.AsArray().Single(c => c!["name"].Text() == "private member")!;
        one["jwk"] = jwk;
        one["token"] = token;
        return file;
    }

    public static TheoryData<int, string> Jwe => Support.Rows(JweData["cases"]!.AsArray());
    public static TheoryData<int, string> Thumbprints => Support.Rows(ThumbprintData["cases"]!.AsArray());
    public static TheoryData<int, string> Refused => Support.Rows(JwtData["refusedKeys"]!.AsArray());

    [Theory, MemberData(nameof(Jwe))]
    public async Task JWEVectors(int index, string name)
    {
        var file = JweData;
        var one = file["cases"]![index]!;
        var decrypter = one["key"]?.Text() == "ec"
            ? new ZitadelPemDecrypter(Ec.ExportPkcs8PrivateKeyPem(), "ECDH-ES+A256KW")
            : new ZitadelPemDecrypter(Rsa.ExportPkcs8PrivateKeyPem());
        string? opened;
        try { opened = await decrypter.DecryptAsync(one["token"].Text()); }
        catch (ZitadelAuthException) { opened = null; }
        Assert.True(one["plaintext"]?.GetValue<string>() == opened, name);
    }

    [Fact]
    public void PEMDecrypter()
    {
        Assert.Equal("config_invalid", Assert.Throws<ZitadelAuthException>(() => new ZitadelPemDecrypter(Weak)).Code);
        Assert.Equal("config_invalid", Assert.Throws<ZitadelAuthException>(() => new ZitadelPemSigner(Weak)).Code);
    }

    [Theory, MemberData(nameof(Thumbprints))]
    public void ThumbprintVectors(int index, string name)
    {
        var one = ThumbprintData["cases"]!.AsArray()[index]!;
        var jwk = one["jwk"]!.DeepClone().AsObject();
        Assert.True(one["thumbprint"].Text() == ZitadelThumbprint.Of(new(jwk, jwk["alg"].Text())), name);
    }

    [Theory, MemberData(nameof(Refused))]
    public async Task RefusedKeys(int index, string name)
    {
        var file = JwtData;
        var one = file["refusedKeys"]![index]!;
        var jwk = one["jwk"]!.DeepClone().AsObject();
        var key = new ZitadelPublicKey(jwk, jwk["kty"].Text() == "RSA" ? "RS256" : "ES256");
        var jwt = new ZitadelJwt(clock: Support.Clock(file["now"]!.GetValue<long>()));
        var error = await Assert.ThrowsAsync<ZitadelAuthException>(() => jwt.VerifyAsync(one["token"].Text(), _ => new([key])));
        Assert.True(error.Code == "token_invalid", name);
    }

    private static readonly ZitadelFixedClock Time = new();
    private static readonly ZitadelJwt Jwts = new(clock: Time);
    private static long At(int offset = 0) => Time.Now().ToUnixTimeSeconds() + offset;

    private static async Task<(string Token, Func<string?, ValueTask<IReadOnlyList<ZitadelPublicKey>>> Keys)> SignedAsync(
        System.Text.Json.Nodes.JsonObject claims, System.Text.Json.Nodes.JsonObject? header = null)
    {
        var signer = ZitadelFakes.Signer();
        return (await Jwts.SignAsync(claims, signer, header), _ => new([signer.PublicKey()]));
    }

    private static System.Text.Json.Nodes.JsonObject Json(string text) => System.Text.Json.Nodes.JsonNode.Parse(text)!.AsObject();

    [Fact]
    public async Task CheckTime()
    {
        foreach (var (claims, want, code) in new[]
        {
            ($$"""{"exp":{{At(-100)}}}""", new ZitadelJwtExpectation(), "token_expired"),
            ("{}", new(), "token_invalid"),
            ($$"""{"exp":{{At(100)}},"nbf":{{At(100)}}}""", new(), "token_invalid"),
            ($$"""{"exp":{{At(100)}},"iss":"x"}""", new(Issuer: "i"), "token_invalid"),
            ($$"""{"exp":{{At(100)}},"aud":["x"]}""", new(Audiences: ["a"]), "token_invalid"),
            ($$"""{"exp":{{At(100)}}}""", new(Types: ["at+jwt"]), "token_invalid"),
            ($$"""{"exp":{{At(2000)}},"iat":{{At(500)}}}""", new(), "token_invalid"),
        })
        {
            var (token, keys) = await SignedAsync(Json(claims));
            await Support.CodeAsync(code, () => Jwts.VerifyAsync(token, keys, want));
        }
        var (slightly, found) = await SignedAsync(Json($$"""{"exp":{{At(-10)}},"iat":{{At(10)}}}"""));
        await Jwts.VerifyAsync(slightly, found);
    }

    [Fact]
    public async Task Claims()
    {
        var (token, keys) = await SignedAsync(Json($$"""{"iss":"i","aud":"a","exp":{{At(10)}}}"""), new() { ["typ"] = "at+jwt" });
        Assert.Equal("i", (await Jwts.VerifyAsync(token, keys, new("i", ["a"], ["application/at+jwt"]))).String("iss"));
        foreach (var audience in new[] { "\"a\"", """["b","a"]""" })
        {
            var (one, set) = await SignedAsync(Json($$"""{"aud":{{audience}},"sub":"x","exp":{{At(10)}}}"""));
            Assert.Equal("x", (await Jwts.VerifyAsync(one, set, new(Audiences: ["a"]))).String("sub"));
        }
    }

    [Fact]
    public async Task KeyFileSigner()
    {
        using var rsa = System.Security.Cryptography.RSA.Create(2048);
        var signer = new ZitadelKeyFileSigner(new System.Text.Json.Nodes.JsonObject
        {
            ["key"] = rsa.ExportRSAPrivateKeyPem(),
            ["keyId"] = "7",
            ["userId"] = "svc",
        }.ToJsonString());
        var token = await Jwts.SignAsync(Json($$"""{"exp":{{At(10)}}}"""), signer, cancellationToken: TestContext.Current.CancellationToken);
        Assert.Equal("svc", signer.Subject);
        await Jwts.VerifyAsync(token, _ => new([signer.PublicKey()]));
        foreach (var content in new[] { "{}", "no json", "null", """{"key":"k","keyId":"1"}""" })
            Support.Field("keyFile", () => new ZitadelKeyFileSigner(content));
    }

    [Fact]
    public async Task ParseRefusesBadTokens()
    {
        byte[] bytes = [251, 255, 254];
        Assert.Equal("-__-", Base64Url.Encode(bytes));
        Assert.True(Base64Url.TryDecode("-__-", out var back));
        Assert.Equal(bytes, back);
        Assert.False(Base64Url.TryDecode("a+b=", out _));
        Assert.True(ZitadelJwt.LooksLike("a.b.c"));
        Assert.False(ZitadelJwt.LooksLike("abc"));
        Support.Code("token_invalid", () => ZitadelJwt.Peek("abc"));
        var (_, keys) = await SignedAsync(Json($$"""{"exp":{{At(10)}}}"""));
        foreach (var token in new[] { "", "a.b", "a.b.c", "e30.bnVsbA.x" })
            await Support.CodeAsync("token_invalid", () => Jwts.VerifyAsync(token, keys));
    }

    private static string NewPem(string algorithm)
    {
        if (algorithm.StartsWith("ES", StringComparison.Ordinal))
        {
            using var ec = System.Security.Cryptography.ECDsa.Create(algorithm == "ES384"
                ? System.Security.Cryptography.ECCurve.NamedCurves.nistP384 : System.Security.Cryptography.ECCurve.NamedCurves.nistP256);
            return ec.ExportPkcs8PrivateKeyPem();
        }
        using var rsa = System.Security.Cryptography.RSA.Create(2048);
        return rsa.ExportPkcs8PrivateKeyPem();
    }

    [Fact]
    public async Task SignAndVerifyEveryAlgorithm()
    {
        var other = ZitadelFakes.Signer();
        // .NET has no built-in Ed25519, so EdDSA is not signed or verified here.
        ZitadelJwt jwts = new([.. ZitadelStandardAlgorithms.All], Time);
        IZitadelSigner[] signers = [.. ZitadelStandardAlgorithms.All.Select(a => new ZitadelPemSigner(NewPem(a.Name), a.Name))];
        foreach (var signer in signers)
        {
            var token = await jwts.SignAsync(Json($$"""{"sub":"ada","exp":{{At(10)}}}"""), signer, cancellationToken: TestContext.Current.CancellationToken);
            Assert.False(signer.PublicKey().Jwk.ContainsKey("d"));
            Assert.Equal("ada", (await jwts.VerifyAsync(token, _ => new([signer.PublicKey()]))).String("sub"));
            await Support.CodeAsync("token_invalid", () => jwts.VerifyAsync(token, _ => new([other.PublicKey()])));
        }
    }

    [Fact]
    public async Task RefusesAHeaderWithALoneSurrogate()
    {
        var signer = ZitadelFakes.Signer();
        foreach (var header in new[] { """{"alg":"\ud800"}""", """{"alg":"ES256","typ":"\udc00","crit":1}""" })
            await Support.CodeAsync("token_invalid", () => Jwts.VerifyAsync($"{Base64Url.Encode(header)}.{Base64Url.Encode("{}")}.AAAA", _ => new([signer.PublicKey()])));
        using var document = System.Text.Json.JsonDocument.Parse("""{"typ":"\ud800","aud":["\udc00"]}""");
        var claims = new ZitadelClaims(document.RootElement);
        Assert.Equal("\uFFFD", claims.String("typ"));
        Assert.Equal(["\uFFFD"], claims.Strings("aud"));
    }

    [Fact]
    public void RefusesWhatIsNotAPrivateKey()
    {
        using var rsa = System.Security.Cryptography.RSA.Create(2048);
        using var ec = ECDsa.Create(ECCurve.NamedCurves.nistP256);
        using var other = ECDsa.Create(ECCurve.NamedCurves.nistP384);
        var open = rsa.ExportSubjectPublicKeyInfoPem();
        var sec1 = ec.ExportECPrivateKeyPem();
        Support.Field("signer", () => new ZitadelPemSigner(open));
        Support.Field("signer", () => new ZitadelPemSigner(sec1, "ES256"));
        Support.Field("signer", () => new ZitadelPemSigner(other.ExportPkcs8PrivateKeyPem(), "ES256"));
        Support.Field("decrypter", () => new ZitadelPemDecrypter(open));
        Support.Field("decrypter", () => new ZitadelPemDecrypter(sec1, "ECDH-ES+A256KW"));
        Support.Field("decrypter", () => new ZitadelPemDecrypter(other.ExportPkcs8PrivateKeyPem(), "ECDH-ES+A256KW"));
    }

    private sealed class Custom(string name) : IZitadelAlgorithm
    {
        public string Name => name;

        public bool Verify(ZitadelPublicKey key, byte[] data, byte[] signature) => true;
    }

    [Fact]
    public void RefusesACustomAlgorithmNamedNoneOrHs()
    {
        foreach (var name in new[] { "none", "HS256" })
            Support.Field("algorithms", () => new ZitadelJwt([new Custom(name)]));
    }

    [Fact]
    public void ReadsAnExponentWithLeadingZeros()
    {
        using var rsa = System.Security.Cryptography.RSA.Create(2048);
        var signer = new ZitadelPemSigner(rsa.ExportPkcs8PrivateKeyPem());
        var jwk = signer.PublicKey().Jwk;
        jwk["e"] = Base64Url.Encode([0, 0, 1, 0, 1]);
        byte[] data = [1, 2, 3];
        var signature = rsa.SignData(data, HashAlgorithmName.SHA256, RSASignaturePadding.Pkcs1);
        Assert.True(ZitadelStandardAlgorithms.All[0].Verify(new(jwk, "RS256"), data, signature));
    }

    [Fact]
    public void RefusesAUserIdThatIsNoText()
    {
        using var rsa = System.Security.Cryptography.RSA.Create(2048);
        var content = new JsonObject { ["key"] = rsa.ExportRSAPrivateKeyPem(), ["keyId"] = "7", ["userId"] = 5, ["clientId"] = "app" };
        Support.Field("keyFile", () => new ZitadelKeyFileSigner(content.ToJsonString()));
    }

    [Fact]
    public void SignerRefusesWrongAlgorithm()
    {
        var bad = new string(PemEncoding.Write("PRIVATE KEY", new byte[3]));
        Support.Field("signer", () => new ZitadelPemSigner("hello"));
        Support.Field("signer", () => new ZitadelPemSigner(bad));
        Support.Field("decrypter", () => new ZitadelPemDecrypter(bad));
        Support.Code("config_invalid", () => new ZitadelPemSigner(NewPem("ES256"), "RS256"));
    }

    [Fact]
    public void ThumbprintRFC7638Vector()
    {
        const string n = "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw";
        var key = new ZitadelPublicKey(new() { ["kty"] = "RSA", ["n"] = n, ["e"] = "AQAB" }, "RS256");
        Assert.Equal("NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs", ZitadelThumbprint.Of(key));
    }

    [Fact]
    public async Task VerifyRefusesNoneAndCritical()
    {
        var (token, keys) = await SignedAsync(Json($$"""{"exp":{{At(10)}}}"""));
        var parts = token.Split('.');
        var changed = $"{parts[0]}.{Base64Url.Encode($$"""{"exp":{{At(99)}}}""")}.{parts[2]}";
        var none = $"{Base64Url.Encode("""{"alg":"none"}""")}.{Base64Url.Encode("{}")}.";
        var (other, _) = await SignedAsync(Json($$"""{"exp":{{At(10)}}}"""));
        foreach (var bad in new[] { changed, none, other, "a.b", "!.!.!" })
            await Support.CodeAsync("token_invalid", () => Jwts.VerifyAsync(bad, keys));
        var (critical, set) = await SignedAsync(Json($$"""{"exp":{{At(10)}}}"""), new() { ["crit"] = new System.Text.Json.Nodes.JsonArray("x") });
        await Support.CodeAsync("token_invalid", () => Jwts.VerifyAsync(critical, set));
        Assert.Equal(["RS256", "PS256", "ES256", "ES384"], ZitadelStandardAlgorithms.All.Select(a => a.Name));
    }
}
