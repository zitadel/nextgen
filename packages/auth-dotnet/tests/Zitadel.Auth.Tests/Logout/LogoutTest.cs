using System.Text.Json.Nodes;
namespace Zitadel.Auth.Tests;

public class LogoutTest
{
    private static JsonObject LogoutData => JsonNode.Parse("""
    {
      "cases": [
        {
          "name": "by session",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImEiLCJzaWQiOiJzMSJ9.RTHbjq1B0HPReio4ytoRDGGOvxSskpwvefxOPUe44wf93agdRN5BbglCvmjAtpdb8QsCKPUQNskZCnu2ItbscFOVdCH02umnfm9ZoAEbllIudvu2X8lGuFVkBSwVz79U4v7vR5tkU8nVNLzJ1IV-AKivUXpciQSyqC18ZLMRjxdCWK10eZDYWRdGlZuAuuaGnUu1-1PGsgr2IsgvSTuDHeKXAxtl03UN1-OlKopm44x9KeWftFrElHU7sm89AgvWCNSJVtKxC6dXfy_VMXht2otIprCMS6QfcBaWrqT6rD61LxpFppBSvg73yo4H-vo0kQtbN8rCjPWHG_g6a9Fcdw",
          "accepted": true
        },
        {
          "name": "by user, type JWT",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImIiLCJzdWIiOiJhZGEifQ.V4JmqHmeQjh6W7QMCZinsSqsZYUyc9JV2-zXTMg3_L7hXZ2aUQBFTuDVGpg3LrcymHTe1Gy7sZIU5DShNZe-fgoe18WPzuN0Yv500b9hqRUF2zfEfJaSukYi_N_7lmM8y-vO0mMP_zEgi0NKJTYAkRoHSJyBR_85GB3fD9QR49p5DE7ZBJivgC-4zDosYumeQs87lkDxr0a--50j2q84pegTNGua2NAhykXBxJo30bcukso9GBOfKyVw9_vFGiuwuIvdUebre6dp4RWzYHO8jkRtOkJECiRJVnkUbYOcQSf9FAgzG3z_43DAurEqn5sSYDtsVf663Z2IkDQS8wRC3A",
          "accepted": true
        },
        {
          "name": "no event",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiYyIsInNpZCI6InMxIn0.aIxmOMgTq5K0VCozfLBe-OkgkNPXrkPASl0nY9vlZ9gu5-Zx9cOVYuOfQeoCR7ylpkX2SE0EV4yTO-ZmPzwqSscnbuK0iVCoOTcAkyOBnTP5cinIBm8UXYVerOOEoeSXliiLMsV6EYZ5wVUynS1Ok2Z-dNGRSiAeIbATQDmiUTUkvxbbGP3hwxCGMTXCGsnlblRGiwNT1aQp1mC55XVKY9-2eR3_t-Fkk16MFepx2S5MdbU2g7epY68irV91wyUvGBY3erwkI2TpzYWzU4l989CUoryAwxnoDPiVQSZ4-u5sBurwRHYvJr3obNuXsyoeSHl5vtaUpF7gaBA5rHWrhQ",
          "accepted": false
        },
        {
          "name": "with nonce",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImQiLCJub25jZSI6Im4iLCJzaWQiOiJzMSJ9.HyEJX9SCDq4yhPtsTIVOqoEWw-wa4EhU0EsKnYJCSuPupMqiUDNR0jXZyycG_c0rTt3apBI7LZ5K1obr9MxomWuITgn8rklsllWLmN5aIdIkMZjITmRi_5ExIRcEe4JqpyrXQUdGQMj5sipcPEBberqpm1wGnuZe54HR5K6yvxXxak4WUdBVHIRrWQt7QginuzvXzB_TMqq7S6Ftt6zIH8z9vCsYc1o9qSfu4EKPegeg9_23Hy2KO8SSMFysFKE_eNs-NKyptz57IsMeDHKf738DtaCIq6s_R8BaTB-aaDkxYev03ysOAHwta_EaJEMTXIMpHfKY6bebAOpXb013HQ",
          "accepted": false
        },
        {
          "name": "wrong audience",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJvdGhlciIsImV2ZW50cyI6eyJodHRwOi8vc2NoZW1hcy5vcGVuaWQubmV0L2V2ZW50L2JhY2tjaGFubmVsLWxvZ291dCI6e319LCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiZSIsInNpZCI6InMxIn0.I-Ghm7aR4kWidOUlIvJwydrViKGSpriCJfCiGZ1mVZo5nIdRUJ1rZg-u5BHcXhJH_Eya2NpYotKGyQHYB6Hztz7CYPH1eMMZUCWD3xzPLmzrcn3yLDV8wCVMdLb9QyTpuIn02YBqWUQjqdnCbAsIgjtgbWttFD77YFqiXJKTHXv2Ah2qO5bfIwsc-AoeIp9MfSuvWlGAhoys0yLQ47tMQ3wJDUXcHzfqtIldplAGfI3zy3kn7_FdN1oD51VlR5TgEkpiqDm4zry80Y6-WKbnPyYPHbVphfGtfIgBSmKZEjD1dwGTVI9USMtuU38eWlyngPC1kxj2103C0E4QwfLVXQ",
          "accepted": false
        },
        {
          "name": "wrong issuer",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZXZpbC5leGFtcGxlLmNvbSIsImp0aSI6ImYiLCJzaWQiOiJzMSJ9.clydkLoJWL-_DEXBQZ_24AJS-KZFpi343EwmPogEQDXlBHtQdboGKQJ6slCu5xJq2WYU8_Q_X6E2eD4c92wkCezB6u85jCcYwSSwuic-ZYMF2YOmg_xAoK9kc0-YYNr6DuqYSi-MIBLnTBfWEAB458MsM1kjV3qWFJj31l4ZW8sw816-xUes_f_vO8ypOpCM-5MnKUe4GQEn_7MisN_cDk8w1gxSGLm3BLbxvksnDxOZFmGQ5sCoRTGlc3LY7J30Y7zx-n-t51nCgV-EtM6wIwJhVB8_lNa8sbSPONLt7qWgA8dtxYR1qefSmM0tziMMnDcnjS5iBdYxmCngbcT9vw",
          "accepted": false
        },
        {
          "name": "expired",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTYzMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImciLCJzaWQiOiJzMSJ9.L0C6TWhY5iGs2K8Catd3B6g6KBo5JIkbSeVLVJdDGZOGcqWOtpUFCKQ-bNMrSwoy_UijwLp0RxK8I1tiwul6daiRoDeEj8FPY016QUb3EOCy-7uonz4asq_JXLSsn5Q4Sabn05jrqmuayoI4cYYcwaweoCMrqz1bIQGr8MV8tJWBQ22M2oDGf1hglNmvOZj5IJroTmvDYwuvIwrSWsMq7GgNHppjeYrbTv7snAugq39f6eYOZG5nFRyyU5oEaGlZyACU4UVX-ryfZU1bdprbsMFOuboJ3y1V-5B3aIBnBC6lJArpnXa01EjeF94jDiFkCiZcLxsXgBuvOOsfWKAHJg",
          "accepted": false
        },
        {
          "name": "no token ID",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsInNpZCI6InMxIn0.Ze1XbfiZEBccodCc7BeGomAng0o4flLv-A9BhkSqxUFzgn6YTJfpC97wPydz9B95Nn4LUOGT0ZRyxQpRTpzEhrhF5DC-QzFsllTCCbNXd1BtZiVNXnmg6ksySF1jBWj22oFoFd01fOMGl6wRXC_wKhhFpES1ZBmrjto2oPc-TwPD6AoW0IG5mMYcErxGIo6VKYwU-sJfCgqI5tktR4Na3IoB0lqBn9zP42sxKDhUvQ85m0e6Wctpy3Sv5JGUYKDLfWqjEMsXMU5ObNHBGOwtc2Vb5gDQzyYicV-O8Z5CKgv-gmR4xYG1Og9ib1mBj4nqqUTT0XYspQu4CgXNtFRfpQ",
          "accepted": false
        },
        {
          "name": "no user and no session",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImgifQ.gvgS2FPIsW9-UywMx-E3ZaqE2ICGANOhMhHOh5BKPHNIdiqF7H1bwAl77od44LI8M-_dkBevWdRL5KKLBTKroVT6ciWnphdDNbdDJYNdFiQse02_O9J3BZ6Mq4sBWuvYpcinaeO8YPLB4dcWoF78lkpNdJCiKScV2sLxVFr9sEECij2lJqCgkfxdLAWvvXz_CcdWN1C1OschaBLYWHqNao-UXZeP1q38MXbz5jQlQ8Bck06Ea68lR04NrzLX5XxO16hRjVYV3av17SnUbh5wODcJ2Hq65dXOiZV-jkKApybjlJZTZZOBjKrAqmKpsum_pKjD2aFye96tgmwkMg0v3A",
          "accepted": false
        },
        {
          "name": "access token type",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImkiLCJzaWQiOiJzMSJ9.iCnt7jkTrk0Sgviat4SxU4Ewe2i7HxgjS5V53sYVcEwFMiUMbrOVLXeGdXwg-MSq9fCFQ8Qku08QydWeytMLWXSJyroKcJkl9ddMxkI7JrTY5AY16HFAEUwMSxShTkUsYE8IeYfpPCkiibE8MVEu-W5ufjoXIIFqWh1y2R8PAy0D1FZ5c15kYngK5LLNQZIjfH_i5Cw-z76UJ0e4W3wiVX5z0FflnzZshSy03DUyPqzDMEbB2ljJVwe56GC59ZvR9BaQBxb6vRdYTBEnBLZ_a-Qrh1NClfQk8MnC8BjlFHaIk0_iNkQGJzKtj6X70KHPwPoSDT7RAAWQKjERw_QFfg",
          "accepted": false
        },
        {
          "name": "wrong key",
          "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImsiLCJzaWQiOiJzMSJ9.ClqV9bu5QwXiqGAWSrLWo9QEnyxF1ra8ZjF2ypd8Hdk2p4l58yjs95ZcFzxivwreQpcG8d3IlZyXlDDB1VMAwfRmM1Ykzg0iTnigtUbkEr_e5Za9uLUyjuVu6kHC3bTQD8pXUs4pFa9jlwLZEHUYaV52R-Z1Rvg0C-9qye-0yJdNSbbgRr5GqrwQ4mmaTRy8WBTRaCAj46k-UnIXnkTXJpedDm07zsVoFplBdt_9yV4krp3mGC3EilhsKc8APpvQUAdVzPlpgQ_K-RVkScU6j8Ju1GOofwEQY-dACr2WC8fzryGYRz-uyKbXQiLyElcz4Ks2evUfiq7JbuRxkbKqJQ",
          "accepted": false
        }
      ],
      "clientId": "app",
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
          }
        ]
      },
      "now": 1800000000
    }
    """)!.AsObject();

    public static TheoryData<int, string> Cases => Support.Rows(LogoutData["cases"]!.AsArray());

    [Theory, MemberData(nameof(Cases))]
    public async Task LogoutVectors(int index, string name)
    {
        var file = LogoutData;
        var one = file["cases"]![index]!;
        var clock = Support.Clock(file["now"]!.GetValue<long>());
        var issuer = file["issuer"].Text();
        var metadata = $$"""{"issuer":"{{issuer}}","authorization_endpoint":"{{issuer}}/authorize","token_endpoint":"{{issuer}}/token","jwks_uri":"{{issuer}}/keys"}""";
        var secret = ZitadelSecret.From(new string('s', 32));
        var lifetime = new ZitadelLifetime(TimeSpan.FromHours(1), TimeSpan.FromHours(1));
        var auth = new ZitadelAuth(new()
        {
            Issuer = issuer,
            ClientId = file["clientId"].Text(),
            RedirectUrl = "https://app.example.com/auth/callback",
            Secrets = [secret],
            Lifetime = lifetime,
        }, new()
        {
            Clock = clock,
            Http = new Stub(r => Task.FromResult(Stub.Json(r.RequestUri!.AbsolutePath.EndsWith("/keys", StringComparison.Ordinal) ? file["jwks"]!.ToJsonString() : metadata))),
            SessionSource = new ZitadelStoredSession(new ZitadelSealer([secret]), lifetime, new ZitadelMemoryStore(), clock: clock),
        });
        var request = new HttpRequestMessage(HttpMethod.Post, "https://app.example.com/auth/backchannel-logout")
        {
            Content = new FormUrlEncodedContent([new("logout_token", one["token"].Text())]),
        };
        using var response = await auth.Logout.BackChannel().ReceiveAsync(request, TestContext.Current.CancellationToken);
        Assert.True(one["accepted"]!.GetValue<bool>() == ((int)response.StatusCode == 200), $"{name}: {(int)response.StatusCode}");
    }

    private static readonly ZitadelLifetime Lasting = new(TimeSpan.FromHours(1), TimeSpan.FromDays(1));

    private sealed class FlakyStore : IZitadelUserSessionStore, IZitadelSessionIndex
    {
        private readonly ZitadelMemoryStore _store = new();
        public bool Fail;
        public Task CreateAsync(ZitadelUserSessionRecord record, CancellationToken cancellationToken = default) => _store.CreateAsync(record, cancellationToken);
        public Task<ZitadelUserSessionRecord?> ReadAsync(ZitadelSessionId id, CancellationToken cancellationToken = default) => _store.ReadAsync(id, cancellationToken);
        public Task<bool> UpdateIfPresentAsync(ZitadelUserSessionRecord record, CancellationToken cancellationToken = default) => _store.UpdateIfPresentAsync(record, cancellationToken);
        public Task DeleteAsync(ZitadelSessionId id, CancellationToken cancellationToken = default) => _store.DeleteAsync(id, cancellationToken);
        public Task DeleteByUserAsync(ZitadelUserId id, CancellationToken cancellationToken = default) => _store.DeleteByUserAsync(id, cancellationToken);
        public Task DeleteByServerSessionAsync(ZitadelServerSessionId id, CancellationToken cancellationToken = default)
        {
            if (!Fail) return _store.DeleteByServerSessionAsync(id, cancellationToken);
            Fail = false;
            throw new InvalidOperationException("down");
        }
    }

    private sealed class World
    {
        public ZitadelFakeIssuer Issuer = new();
        public FlakyStore Store = new();
        public ZitadelStoredSession Source;
        public ZitadelAuth Auth;
        public ZitadelUserSession Session = null!;
        public string Cookie = "";

        public static async Task<World> StartAsync()
        {
            var world = new World();
            var config = world.Issuer.Config();
            world.Source = new(new ZitadelSealer(config.Secrets!), Lasting, world.Store, world.Issuer.Clock);
            world.Auth = new(config, world.Issuer.Options() with { SessionSource = world.Source });
            world.Session = ZitadelFakes.User(world.Issuer.Clock) with
            {
                ServerSessionId = ZitadelServerSessionId.From("server-session-1"),
                Tokens = new ZitadelTokenSet(ZitadelAccessToken.From("fake-access-token")) { IdToken = ZitadelIdToken.From("id-token") },
            };
            world.Cookie = (await world.Source.SaveAsync(world.Session))[0].Split(';')[0];
            return world;
        }

        private World()
        {
            Source = null!;
            Auth = null!;
        }

        public HttpRequestMessage Request => Support.Get("/logout", ("cookie", Cookie));
        public async Task<bool> StoredAsync() => await Store.ReadAsync(Session.Id) is not null;

        public async Task<int> PostAsync(System.Text.Json.Nodes.JsonObject? claims = null, string type = "JWT")
        {
            var all = new System.Text.Json.Nodes.JsonObject
            {
                ["aud"] = Issuer.ClientId,
                ["sid"] = "server-session-1",
                ["jti"] = "1",
                ["auth_time"] = null,
                ["events"] = new System.Text.Json.Nodes.JsonObject { ["http://schemas.openid.net/event/backchannel-logout"] = new System.Text.Json.Nodes.JsonObject() },
            };
            foreach (var (name, value) in claims ?? []) all[name] = value?.DeepClone();
            return await SendAsync(await Issuer.TokenAsync(all, type));
        }

        public async Task<int> SendAsync(string token)
        {
            var request = Support.Request("/auth/backchannel-logout", HttpMethod.Post);
            request.Content = new FormUrlEncodedContent([new("logout_token", token)]);
            using var response = await Auth.Logout.BackChannel().ReceiveAsync(request);
            return (int)response.StatusCode;
        }
    }

    private static async Task<string> FinishAsync(World world, ZitadelRedirect redirect)
    {
        var state = Query.Parse(redirect.Location.Query).Get("state");
        var back = Support.Get($"/auth/logout/callback?state={state}", ("cookie", redirect.Cookies[1].Split(';')[0]));
        return (await world.Auth.Logout.FinishAsync(back)).Location.OriginalString;
    }

    [Fact]
    public void KeepsTheInternalPartsOutOfThePublicModule() =>
        Assert.DoesNotContain(typeof(ZitadelAuth).Assembly.GetExportedTypes(), type => type.Name == "BackChannelReceiver");

    [Fact]
    public async Task ClearsTheCookieAlsoWhenTheMetadataCannotBeRead()
    {
        var down = await World.StartAsync();
        down.Issuer.Answers["/.well-known/openid-configuration"] = () => new(System.Net.HttpStatusCode.InternalServerError);
        var local = await down.Auth.Logout.StartAsync(down.Request, new("/bye"), TestContext.Current.CancellationToken);
        Assert.Equal("/bye", local.Location.OriginalString);
        Assert.Contains("Max-Age=0", local.Cookies[0], StringComparison.Ordinal);
    }

    [Fact]
    public async Task EndsTheSessionAndSendsTheUserToTheServer()
    {
        var world = await World.StartAsync();
        var redirect = await world.Auth.Logout.StartAsync(world.Request, new("/bye"), TestContext.Current.CancellationToken);
        Assert.Equal("/logout", redirect.Location.AbsolutePath);
        Assert.Equal("https://app.example.com/auth/logout/callback", Query.Parse(redirect.Location.Query).Get("post_logout_redirect_uri"));
        Assert.False(await world.StoredAsync());
        Assert.Contains("Max-Age=0", redirect.Cookies[0], StringComparison.Ordinal);
        Assert.Equal("/bye", await FinishAsync(world, redirect));
    }

    [Fact]
    public async Task KeepsADotInTheReturnAddress()
    {
        var dotted = await World.StartAsync();
        Assert.Equal("/bye.html", await FinishAsync(dotted, await dotted.Auth.Logout.StartAsync(dotted.Request, new("/bye.html"), TestContext.Current.CancellationToken)));
    }

    [Fact]
    public async Task RefusesAReturnWithAWrongState()
    {
        var world = await World.StartAsync();
        await Support.CodeAsync("callback_invalid", () => world.Auth.Logout.FinishAsync(Support.Get("/auth/logout/callback?state=x")));
    }

    [Theory]
    [InlineData("shorter")]
    [InlineData("longer")]
    [InlineData("in another case")]
    public async Task RefusesAStateThatIs(string kind)
    {
        var world = await World.StartAsync();
        var redirect = await world.Auth.Logout.StartAsync(world.Request, new("/bye"), TestContext.Current.CancellationToken);
        var state = Query.Parse(redirect.Location.Query).Get("state")!;
        var changed = kind switch { "shorter" => state[1..], "longer" => $"{state}x", _ => state.ToUpperInvariant() };
        var back = Support.Get($"/auth/logout/callback?state={changed}", ("cookie", redirect.Cookies[1].Split(';')[0]));
        await Support.CodeAsync("callback_invalid", () => world.Auth.Logout.FinishAsync(back));
    }

    [Fact]
    public async Task IsRefusedWhenTheApplicationDidNotSealIt()
    {
        var world = await World.StartAsync();
        await Support.CodeAsync("callback_invalid", () => world.Auth.Logout.FinishAsync(Support.Get("/auth/logout/callback?state=x", ("cookie", "__Host-zitadel-logout=x./bye"))));
    }

    [Fact]
    public async Task SendsTheIdTokenAndCancelsTheRefreshToken()
    {
        var world = await World.StartAsync();
        var revoked = await world.Auth.Logout.StartAsync(world.Request, new(RevokeTokens: true), TestContext.Current.CancellationToken);
        Assert.Equal("id-token", Query.Parse(revoked.Location.Query).Get("id_token_hint"));
        Assert.Contains(world.Issuer.Requests, r => r.Url.AbsolutePath == "/revoke");
    }

    [Fact]
    public async Task EndsTheLocalSessionAlsoWhenATokenCannotBeCancelled()
    {
        var failing = await World.StartAsync();
        failing.Issuer.Answers["/revoke"] = () => new(System.Net.HttpStatusCode.InternalServerError);
        await failing.Auth.Logout.StartAsync(failing.Request, new(RevokeTokens: true), TestContext.Current.CancellationToken);
        Assert.False(await failing.StoredAsync());
    }

    [Fact]
    public async Task CancelsTheTokensOfEachResourceAndSkipsOneWithoutAToken()
    {
        var world = await World.StartAsync();
        var session = (await world.Source.ReadAsync(world.Session.Id, TestContext.Current.CancellationToken))!;
        var orders = ZitadelResourceUrl.From("https://orders.example.com");
        await world.Source.SaveAsync(session with
        {
            Tokens = session.Tokens with { RefreshToken = ZitadelRefreshToken.From("refresh") },
            RequestedResources = new Dictionary<ZitadelResourceUrl, ZitadelProjectId?> { [ZitadelResourceUrl.From("https://payroll.example.com")] = null },
            ResourceTokens = new Dictionary<ZitadelResourceUrl, ZitadelTokenSet> { [orders] = new(ZitadelAccessToken.From("orders-token")) },
        }, TestContext.Current.CancellationToken);
        await world.Auth.Logout.StartAsync(world.Request, new(RevokeTokens: true), TestContext.Current.CancellationToken);
        Assert.Equal(["refresh", "fake-access-token", "orders-token"],
            world.Issuer.Requests.Where(r => r.Url.AbsolutePath == "/revoke").Select(r => r.Form("token")));
    }

    [Fact]
    public async Task GoesToTheReturnPageWithoutASession()
    {
        var world = await World.StartAsync();
        var redirect = await world.Auth.Logout.StartAsync(Support.Get("/"), new("/bye"), TestContext.Current.CancellationToken);
        Assert.Equal("/bye", redirect.Location.OriginalString);
        Assert.Empty(redirect.Cookies);
    }

    [Fact]
    public async Task DoesNotReturnToAForeignAddress()
    {
        var world = await World.StartAsync();
        var foreign = await world.Auth.Logout.StartAsync(Support.Get("/"), new("https://evil.example.com"), TestContext.Current.CancellationToken);
        Assert.Equal("/", foreign.Location.OriginalString);
    }

    [Theory]
    [InlineData("JWT")]
    [InlineData("logout+jwt")]
    [InlineData("Logout+JWT")]
    [InlineData("application/JWT")]
    public async Task EndsTheSessionsForATokenOfTypeX(string type)
    {
        var world = await World.StartAsync();
        Assert.Equal(200, await world.PostAsync(type: type));
        Assert.False(await world.StoredAsync());
    }

    public static TheoryData<string> RefusedClaims => new()
    {
        """{"nonce":"n"}""",
        """{"events":{}}""",
        """{"events":{"http://schemas.openid.net/event/backchannel-logout":1}}""",
        """{"jti":null}""",
        """{"sid":null,"sub":null}""",
        """{"aud":"x"}""",
        """{"events":{"http://schemas.openid.net/event/backchannel-logout":[]}}""",
    };

    [Theory]
    [MemberData(nameof(RefusedClaims))]
    public async Task RefusesATokenWithTheClaims(string claims)
    {
        var bad = await World.StartAsync();
        Assert.Equal(400, await bad.PostAsync(System.Text.Json.Nodes.JsonNode.Parse(claims)!.AsObject()));
        Assert.True(await bad.StoredAsync());
    }

    [Theory]
    [InlineData("Logout+JWT", 200)]
    [InlineData("at+jwt", 400)]
    public async Task AnswersATokenWithTheType(string type, int status)
    {
        var world = await World.StartAsync();
        Assert.Equal(status, await world.PostAsync(type: type));
    }

    [Fact]
    public async Task AcceptsOnlyOneOfTwoEqualMessagesAtTheSameMoment()
    {
        var world = await World.StartAsync();
        var answers = await Task.WhenAll(world.PostAsync(), world.PostAsync());
        Assert.Equal([200, 400], answers.Order());
    }

    [Fact]
    public async Task AcceptsTheSameMessageAgainAfterAFailedDelete()
    {
        var world = await World.StartAsync();
        world.Store.Fail = true;
        Assert.Equal(503, await world.PostAsync());
        Assert.Equal(200, await world.PostAsync());
        Assert.False(await world.StoredAsync());
    }

    [Fact]
    public async Task RefusesARepeatedMessageAndAnotherMethod()
    {
        var world = await World.StartAsync();
        Assert.Equal(200, await world.PostAsync());
        Assert.Equal(400, await world.PostAsync());
        using var get = await world.Auth.Logout.BackChannel().ReceiveAsync(Support.Get("/auth/backchannel-logout"), TestContext.Current.CancellationToken);
        Assert.Equal(405, (int)get.StatusCode);
    }

    [Fact]
    public async Task MarksALogoutMessageUnderTheSharedReplayKey()
    {
        var world = await World.StartAsync();
        Assert.Equal(200, await world.PostAsync());
        Assert.NotNull(await world.Auth.Cache.GetAsync($"zitadel:replay:logout:{Crypto.Sha256(string.Join('\n', world.Issuer.Issuer, "1"))}", TestContext.Current.CancellationToken));
    }

    [Fact]
    public async Task KeepsTheSameMessageIdOfTwoIssuersApart()
    {
        var other = "https://other.example.com";
        var first = await World.StartAsync();
        var second = await World.StartAsync();
        var cache = new ZitadelMemoryCache(clock: first.Issuer.Clock);
        first.Auth = new(first.Issuer.Config(), first.Issuer.Options() with { SessionSource = first.Source, Cache = cache });
        second.Auth = new(second.Issuer.Config() with { Issuer = other }, second.Issuer.Options() with
        {
            SessionSource = second.Source,
            Cache = cache,
            ServerMetadata = new ZitadelServerMetadata(other, $"{other}/token") { KeysUrl = $"{other}/keys" },
        });
        Assert.Equal(200, await first.PostAsync());
        Assert.Equal(200, await second.PostAsync(new() { ["iss"] = other }));
        Assert.Equal(400, await second.PostAsync(new() { ["iss"] = other }));
    }

    [Fact]
    public async Task RefusesTextThatIsNoToken()
    {
        var world = await World.StartAsync();
        Assert.Equal(400, await world.SendAsync("nonsense"));
    }

    [Fact]
    public async Task RefusesABodyOfMoreThan1MiB()
    {
        var large = await World.StartAsync();
        Assert.Equal(400, await large.PostAsync(new() { ["padding"] = new string('a', 1024 * 1024) }));
        Assert.True(await large.StoredAsync());
    }

    [Fact]
    public void HasNoBackChannelWithTheCookieSession()
    {
        var issuer = new ZitadelFakeIssuer();
        Support.Field("sessionSource", () => new ZitadelAuth(issuer.Config(), issuer.Options()).Logout.BackChannel());
    }

    [Fact]
    public async Task GoesToTheReturnPage()
    {
        var auth = new ZitadelAuth(new()
        {
            Issuer = "https://id.example.com",
            ProjectId = "abc",
            ProjectSecret = ZitadelSecret.From("x"),
            DefaultReturnTo = "/bye",
        }, new() { Http = new Stub(_ => throw new HttpRequestException("down")) });
        var redirect = await auth.Logout.StartAsync(Support.Request("/auth/logout", HttpMethod.Post, ("cookie", "__Host-zitadel_session_abc=tok")),
            cancellationToken: TestContext.Current.CancellationToken);
        Assert.Equal("/bye", redirect.Location.OriginalString);
        Assert.Equal(["__Host-zitadel_session_abc=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure"], redirect.Cookies);
    }

    public static TheoryData<string, string> ReturnTargets => new()
    {
        { "/orders?page=2", "/orders?page=2" },
        { "/", "/" },
        { "//evil.example.com", "/" },
        { "/\\evil.example.com", "/" },
        { "/%2F%2Fevil.example.com", "/" },
        { "/%5Cevil.example.com", "/" },
        { "https://evil.example.com/a", "/" },
        { "javascript:alert(1)", "/" },
        { "orders", "/" },
    };

    [Theory]
    [MemberData(nameof(ReturnTargets))]
    public async Task ReturnsFromToLocation(string returnTo, string location)
    {
        var world = await World.StartAsync();
        Assert.Equal(location, (await world.Auth.Logout.StartAsync(Support.Get("/logout"), new(returnTo), TestContext.Current.CancellationToken)).Location.OriginalString);
    }
}
