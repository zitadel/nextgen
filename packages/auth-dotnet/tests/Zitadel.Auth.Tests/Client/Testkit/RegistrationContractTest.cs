using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class RegistrationContractTest
{
    public class FixedRegistration
    {
        [Fact]
        public async Task PassesTheContract()
        {
            using var document = System.Text.Json.JsonDocument.Parse(
                """{"issuer":"https://issuer.example.com","token_endpoint":"https://issuer.example.com/token"}""");
            var server = ZitadelServerMetadata.Parse(document.RootElement, "https://issuer.example.com");
            var cases = ZitadelRegistrationContract.Cases(
                () => new ZitadelFixedRegistration(ZitadelIssuer.From(server.Issuer), ZitadelClientId.From("c")), server);
            foreach (var one in cases) await one.RunAsync();
        }
    }
}
