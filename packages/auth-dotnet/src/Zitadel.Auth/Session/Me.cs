using System.Text.Json;

namespace Zitadel.Auth;

/// <summary>Reads of the signed in user's own data in the hosted mode.</summary>
public sealed class ZitadelMe
{
    private readonly Func<string, bool, IReadOnlyDictionary<string, string>?, CancellationToken, Task<JsonElement>> _read;

    internal ZitadelMe(Func<string, bool, IReadOnlyDictionary<string, string>?, CancellationToken, Task<JsonElement>> read) => _read = read;

    public Task<JsonElement> ProfileAsync(IReadOnlyDictionary<string, string>? query = null, CancellationToken cancellationToken = default) => _read("users/me", true, query, cancellationToken);
    public Task<JsonElement> UserSchemaAsync(IReadOnlyDictionary<string, string>? query = null, CancellationToken cancellationToken = default) => _read("users/me/schema", true, query, cancellationToken);
    public Task<JsonElement> SessionDetailsAsync(IReadOnlyDictionary<string, string>? query = null, CancellationToken cancellationToken = default) => _read("sessions/me", true, query, cancellationToken);
    public Task<JsonElement> SessionsAsync(IReadOnlyDictionary<string, string>? query = null, CancellationToken cancellationToken = default) => _read("users/me/sessions", true, query, cancellationToken);
    public Task<JsonElement> PasskeysAsync(IReadOnlyDictionary<string, string>? query = null, CancellationToken cancellationToken = default) => _read("users/me/passkeys", true, query, cancellationToken);
    public Task<JsonElement> IdentityLinksAsync(IReadOnlyDictionary<string, string>? query = null, CancellationToken cancellationToken = default) => _read("users/me/identity_links", true, query, cancellationToken);
    public Task<JsonElement> ConsentsAsync(IReadOnlyDictionary<string, string>? query = null, CancellationToken cancellationToken = default) => _read("users/me/consents", true, query, cancellationToken);
    public Task<JsonElement> PasswordStateAsync(IReadOnlyDictionary<string, string>? query = null, CancellationToken cancellationToken = default) => _read("users/me/password", true, query, cancellationToken);
    public Task<JsonElement> AccessTokensAsync(IReadOnlyDictionary<string, string>? query = null, CancellationToken cancellationToken = default) => _read("users/me/personal_access_tokens", false, query, cancellationToken);
    public Task<JsonElement> TeamsAsync(IReadOnlyDictionary<string, string>? query = null, CancellationToken cancellationToken = default) => _read("users/me/teams", true, query, cancellationToken);
}
