namespace Zitadel.Auth;

internal sealed record AuthParts(ZitadelServices Services, IZitadelDialect Dialect, IZitadelCredential Credential)
{
    public static AuthParts Of(ZitadelAuthConfig config, ZitadelAuthOptions options)
    {
        if (config.ClientSecret is not null && options.Credential is not null) throw ZitadelAuthException.Config("clientSecret, credential");
        // In the hosted mode there is no client: the credential is never used.
        var clientId = string.IsNullOrEmpty(config.ClientId) ? ZitadelClientId.From("hosted") : ZitadelClientId.From(config.ClientId);
        return new(
            new ZitadelServices(options.Http, options.Clock, options.Random, options.Cache, options.Locker, options.Timeout ?? config.Timeout),
            options.Dialect ?? new ZitadelV4Dialect(),
            options.Credential ?? (string.IsNullOrEmpty(config.ClientId) && !config.IsHosted ? new ZitadelNoClientCredential()
                : config.ClientSecret is { } secret ? new ZitadelSecretCredential(clientId, secret)
                : new ZitadelPublicCredential(clientId)));
    }
}
