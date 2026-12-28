namespace Zitadel.Auth;

/// <summary>Remembers a proof so that it works only once.</summary>
public sealed class ZitadelReplayGuard(IZitadelCache cache)
{
    public async ValueTask<bool> FirstAsync(string kind, string value, TimeSpan life, CancellationToken cancellationToken = default)
    {
        var key = $"zitadel:replay:{kind}:{Crypto.Sha256(value)}";
        try
        {
            return await cache.AddIfAbsentAsync(key, life > TimeSpan.FromSeconds(1) ? life : TimeSpan.FromSeconds(1), cancellationToken).ConfigureAwait(false);
        }
        catch (Exception cause) when (cause is not ZitadelAuthException and not OperationCanceledException)
        {
            throw new ZitadelAuthException(ZitadelErrorCode.StoreUnavailable, cause: cause);
        }
    }
}
