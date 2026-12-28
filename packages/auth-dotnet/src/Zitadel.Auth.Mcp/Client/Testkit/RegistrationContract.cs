namespace Zitadel.Auth.Mcp;

/// <summary>Tests every <see cref="IZitadelRegistration"/> must pass.</summary>
public static class ZitadelRegistrationContract
{
    public static IReadOnlyList<ZitadelContractCase> Cases(Func<IZitadelRegistration> create, ZitadelServerMetadata server) =>
    [
        new("gives the same client each time", async () =>
        {
            var registration = create();
            var first = await registration.ClientAsync(server) ?? throw new InvalidOperationException("no client for the server of the contract");
            var second = await registration.ClientAsync(server);
            Expect.Equal(second?.ClientId, first.ClientId, "client ID");
        }),
        new("gives a credential that signs a token request", async () =>
        {
            var found = await create().ClientAsync(server) ?? throw new InvalidOperationException("no client for the server of the contract");
            var request = await found.Credential.AuthenticateAsync(new ZitadelTokenRequest(server.TokenEndpoint,
                new Dictionary<string, string>(), new Dictionary<string, string>(), server.Issuer, found.ClientId));
            if (request.Body.Count == 0 && request.Headers.Count == 0) throw new InvalidOperationException("the credential did not identify the client");
        }),
    ];
}
