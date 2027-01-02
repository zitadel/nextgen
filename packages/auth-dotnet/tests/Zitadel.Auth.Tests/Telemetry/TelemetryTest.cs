namespace Zitadel.Auth.Tests;

public class TelemetryTest
{
    [Fact]
    public void NamesSevenDifferentMetricsOfTheLibrary()
    {
        var names = typeof(ZitadelAttributes).GetFields().Where(f => f.Name.StartsWith("Metric", StringComparison.Ordinal))
            .Select(f => (string)f.GetRawConstantValue()!).ToList();
        Assert.Equal(7, names.Distinct().Count());
        Assert.All(names, name => Assert.StartsWith("zitadel.auth.", name, StringComparison.Ordinal));
    }
}
