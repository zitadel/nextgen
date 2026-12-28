using System.Text.Json.Nodes;
using Zitadel.Auth.Mcp;

namespace Zitadel.Auth.Tests;

public class RegistrationTest
{
    private static readonly Uri Url = new("https://agent.example.com/client.json");
    private static readonly ZitadelClientInfo Info = new("a", [new Uri("https://a.example/cb")]);

    public class ClientDocument
    {
        [Fact]
        public async Task ServesItselfWithALifetime()
        {
            var document = new ZitadelClientDocument(Url, Info, cacheForSeconds: 600);
            using var response = document.Handle(new(HttpMethod.Get, Url));
            Assert.Equal("public, max-age=600", response.Headers.CacheControl!.ToString().Replace("max-age=600, public", "public, max-age=600"));
            var body = JsonNode.Parse(await response.Content.ReadAsStringAsync(TestContext.Current.CancellationToken))!;
            Assert.Equal((Url.AbsoluteUri, "web", "none"),
                (body["client_id"].Text(), body["application_type"].Text(), body["token_endpoint_auth_method"].Text()));
            Assert.Equal(405, (int)document.Handle(new(HttpMethod.Post, Url)).StatusCode);
            Assert.Equal(404, (int)document.Handle(new(HttpMethod.Get, new Uri(Url, "/other"))).StatusCode);
        }

        [Fact]
        public void SaysNativeForLocalRedirectAddressesOnly()
        {
            var document = new ZitadelClientDocument(Url, new("a", [new Uri("http://127.0.0.1/cb")]));
            Assert.Equal("native", JsonNode.Parse(document.ToJson())!["application_type"].Text());
        }

        [Fact]
        public void ListsThePublicKeyOfASigner()
        {
            var signer = ZitadelFakes.Signer();
            var document = JsonNode.Parse(new ZitadelClientDocument(Url, Info, signer).ToJson())!;
            Assert.Equal("private_key_jwt", document["token_endpoint_auth_method"].Text());
            var key = document["jwks"]!["keys"]![0]!;
            Assert.Equal(("sig", signer.PublicKey().Algorithm), (key["use"].Text(), key["alg"].Text()));
        }

        [Fact]
        public async Task AppliesWhereTheServerReadsDocuments()
        {
            var document = new ZitadelClientDocument(Url, Info);
            Assert.Null(await document.ClientAsync(Server(false), TestContext.Current.CancellationToken));
            var found = await document.ClientAsync(Server(true), TestContext.Current.CancellationToken);
            Assert.Equal(Url.AbsoluteUri, found!.ClientId.Value);
        }

        [Theory]
        [InlineData("https://agent.example.com")]
        [InlineData("http://agent.example.com/c.json")]
        [InlineData("https://u@agent.example.com/c.json")]
        [InlineData("https://agent.example.com/c.json#x")]
        public void Refuses(string address)
        {
            var error = Assert.Throws<ZitadelAuthException>(() => new ZitadelClientDocument(new Uri(address), Info));
            Assert.Equal(("config_invalid", "clientDocument"), (error.Code, error.Field));
        }

        private static ZitadelServerMetadata Server(bool documents)
        {
            using var parsed = System.Text.Json.JsonDocument.Parse(
                $$"""{"issuer":"https://issuer.example.com","token_endpoint":"https://issuer.example.com/token","client_id_metadata_document_supported":{{(documents ? "true" : "false")}}}""");
            return ZitadelServerMetadata.Parse(parsed.RootElement, "https://issuer.example.com");
        }
    }
}
