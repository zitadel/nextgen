namespace Zitadel.Auth;

/// <summary>A secret value. It never appears in a message, a log or a JSON dump; <see cref="Reveal"/> returns it.</summary>
[System.Diagnostics.DebuggerDisplay("[redacted]")]
public class ZitadelSecret : IEquatable<ZitadelSecret>
{
    internal const string Redacted = "[redacted]";
    [System.Diagnostics.DebuggerBrowsable(System.Diagnostics.DebuggerBrowsableState.Never)]
    private readonly string _value;

    protected ZitadelSecret(string value) => _value = Text.Required(value, "secret");

    public static ZitadelSecret From(string value) => new(value);
    public string Reveal() => _value;
    public override string ToString() => Redacted;

    public bool Equals(ZitadelSecret? other) => other is not null && other.GetType() == GetType() && Crypto.Same(_value, other._value);
    public override bool Equals(object? obj) => Equals(obj as ZitadelSecret);
    public override int GetHashCode() => GetType().GetHashCode();
}

public sealed class ZitadelAccessToken : ZitadelSecret
{
    private ZitadelAccessToken(string value) : base(value) { }
    public static new ZitadelAccessToken From(string value) => new(value);
}

public sealed class ZitadelRefreshToken : ZitadelSecret
{
    private ZitadelRefreshToken(string value) : base(value) { }
    public static new ZitadelRefreshToken From(string value) => new(value);
}

public sealed class ZitadelIdToken : ZitadelSecret
{
    private ZitadelIdToken(string value) : base(value) { }
    public static new ZitadelIdToken From(string value) => new(value);
}
