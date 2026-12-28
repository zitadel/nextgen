using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class AddressTest
{
    [Fact]
    public void OnlyPublicAddressesAreDialed()
    {
        var file = Vectors.Load("addresses");
        foreach (var address in file["private"].Texts()) Assert.True(ZitadelAddresses.IsPrivate(address), address);
        foreach (var address in file["public"].Texts()) Assert.False(ZitadelAddresses.IsPrivate(address), address);
        Ran.All("addresses", "private");
        Ran.All("addresses", "public");
    }
}
