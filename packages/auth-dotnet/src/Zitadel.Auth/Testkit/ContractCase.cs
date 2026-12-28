namespace Zitadel.Auth;

/// <summary>One case of a contract kit. Run it with any test framework.</summary>
public sealed record ZitadelContractCase(string Name, Func<Task> RunAsync);

internal static class Expect
{
    public static void Equal<T>(T actual, T expected, string what)
    {
        if (!EqualityComparer<T>.Default.Equals(actual, expected))
            throw new InvalidOperationException($"{what}: expected {expected}, got {actual}");
    }
}
