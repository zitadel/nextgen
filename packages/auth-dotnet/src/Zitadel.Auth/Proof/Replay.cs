namespace Zitadel.Auth;

/// <summary>Remembers a proof so that it works only once.</summary>
public sealed class ZitadelReplayGuard(IZitadelCache cache)
{
    public ValueTask<bool> FirstAsync(string kind, string value, TimeSpan life, CancellationToken cancellationToken = default) =>
        AddAsync(kind, value, life, null, cancellationToken);

    /// <summary>
    /// As the other method, and the <paramref name="quota"/> counts the value against an owner: a new value of an owner
    /// that is at the limit is <c>proof_limit_reached</c>.
    /// </summary>
    public ValueTask<bool> FirstAsync(string kind, string value, TimeSpan life, ZitadelQuota quota,
        CancellationToken cancellationToken = default) => AddAsync(kind, value, life, quota, cancellationToken);

    private async ValueTask<bool> AddAsync(string kind, string value, TimeSpan life, ZitadelQuota? quota,
        CancellationToken cancellationToken)
    {
        var key = $"zitadel:replay:{kind}:{Crypto.Sha256(value)}";
        var kept = life > TimeSpan.FromSeconds(1) ? life : TimeSpan.FromSeconds(1);
        ZitadelAddOutcome outcome;
        try
        {
            if (quota is null) return await cache.AddIfAbsentAsync(key, kept, cancellationToken).ConfigureAwait(false);
            var hashed = quota with { Owner = $"zitadel:replay:owner:{Crypto.Sha256(quota.Owner)}" };
            outcome = await cache.AddWithinLimitAsync(key, kept, hashed, cancellationToken).ConfigureAwait(false);
        }
        catch (Exception cause) when (cause is not ZitadelAuthException and not OperationCanceledException)
        {
            throw new ZitadelAuthException(ZitadelErrorCode.StoreUnavailable, cause: cause);
        }
        return outcome switch
        {
            ZitadelAddOutcome.Added => true,
            ZitadelAddOutcome.Present => false,
            ZitadelAddOutcome.OverLimit => throw new ZitadelAuthException(ZitadelErrorCode.ProofLimitReached),
            _ => throw new ZitadelAuthException(ZitadelErrorCode.StoreUnavailable),
        };
    }
}
