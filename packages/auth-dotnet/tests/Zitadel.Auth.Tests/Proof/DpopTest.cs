using System.Security.Cryptography;
using System.Text.Json.Nodes;
using static Zitadel.Auth.Tests.Support;

namespace Zitadel.Auth.Tests;

public class DpopTest
{
    private static JsonObject DpopData => Generated(JsonNode.Parse("""
    {
      "ath": "SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0",
      "cases": [
        {
          "name": "a valid proof",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
          "result": "ok"
        },
        {
          "name": "an ES256 proof",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "m-TMNIgoJKPdmD_emc8_MI0w6-XG02GMSLu193zVNLE",
          "proof": "eyJhbGciOiJFUzI1NiIsImp3ayI6eyJrdHkiOiJFQyIsImNydiI6IlAtMjU2IiwieCI6IkRWMWpNck12T0wySHktQ3lnWWJRMjlXTmFYVDVRSkZZVWVKYTVwZEJiZ0UiLCJ5IjoiWDg1dmZJWVFua2xuWmNTUGE4d0RGMFdaSWJLcW5UQTk2T1RIUm5FNTYySSJ9LCJ0eXAiOiJkcG9wK2p3dCJ9.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.A67jmgURU2Xqgt-14tyGt7OwJmOm5t8iZ2NDmUqj-75cRTavnxnRl8O6luuKWW4eoSHCZrLKUsVSpDRRvTKM1g",
          "result": "ok"
        },
        {
          "name": "iat at the start of the window",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5NzAwLCJqdGkiOiJpZC0xIn0.-x4Z8_72jFjooxUTM7-V87VUjA9QzfsV7q6zPQjhB25r6B40QWjhD-NgSRl7NxCyMbJmfF3-_jZQYXaRPlXNBQ",
          "result": "ok"
        },
        {
          "name": "iat at the end of the window",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAwLCJqdGkiOiJpZC0xIn0.DIUxJ-y80UNom0Hy87avEziWCGkg2cJSD9j73x5HEFoL2WZRy_NCTXYv5cs2U72zeq7OXXCQrdTeLUtPztSXAg",
          "result": "ok"
        },
        {
          "name": "iat too old",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5Njk5LCJqdGkiOiJpZC0xIn0.FtyecDcJ4pzTXuGtudKDXZZXzZ7lXbxNE5OVVzfHDmMmX1MMhZMGMnUcDdZ5cqiFCRC__R5NzHnKHPI0ruLkBQ",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "iat too far ahead",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAxLCJqdGkiOiJpZC0xIn0.gs0D6ghvmzm2NV23JT8d7wBv5qCcpSivZ_MtQVN7wJOabXuVYUzlTrT_S7I7JxDz57WHsFo-8N8imwB-eJ_YBQ",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "no iat",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwianRpIjoiaWQtMSJ9.5I0-uvvILCEnjQCIFFJkP1sK_qyw7hSkR5N-Vh7okyPUI--2hTykgos-cExwFSHPIbq24PBFiIxd23ApldNUDA",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "iat is text",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoiMTcwMDAwMDAwMCIsImp0aSI6ImlkLTEifQ.npFd5P5DM2ZSnaC9dWQxf-zF6acDbmL-0A0uD3ckDzzUjeKbIgJK60H1Fs2ThmwBipv95E8FqdGCIvfzgpCMBQ",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "no jti",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwfQ._CrZ2QVOhziK0ZXoAlN_DOsHYiP9B4uDbYr_PF_HANwBeKJVO7l6TeBDnd9uz6mCY7qavPprvDoJWzNIQN77Bg",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "another method",
          "now": 1700000000,
          "method": "DELETE",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "htm in lower case",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiZ2V0IiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0._Dj_AdJE7tqcPj209HgVvG563pBzjrOehloKqkDDE5W-KaQrhCymhcFNiWjbMkhOY-RYjGinQqPdZ859ijZECQ",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "another path",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/other",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "another host",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9ldmlsLmV4YW1wbGUuY29tL29yZGVycyIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9.ZC7B7UwHhomY6tM8hqjvwrRpbuu5X4Yn47zliI1qGeADMXuIgafEBb3uZQ6VaOUjT4R6IpkzihgJ64p1QBIwBw",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "another scheme",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cDovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.vpSG4yunb4HRYNybJfayZZPI0GyLRDmqC7v3tiwQsUI50sBgWBNH_SRIUWMpGQEkeYO8aRHed_7eMdZEDBz6AQ",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "htu with user info",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hQGFwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.MyA1auvJqx1kraJnKhdFiTbVrU5A3R6K-0SsNMFeil8RSpvtOslATy6h0_b2LjHHsCVnZSj79PMC-dB9cbnRDg",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "htu with query, fragment, default port and capitals",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiSFRUUFM6Ly9BUEkuZXhhbXBsZS5jb206NDQzL29yZGVycz94PTEjeSIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9.cLoEwAX3qAwYCxReEL6WcYDin_xDzIkLtfCTZDLrQxOczLzaaOxbBIXMCmVaG7jPR7i5WJG6Xx08iBXUe-P3Dw",
          "result": "ok"
        },
        {
          "name": "the query of the request is ignored",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders?page=2",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
          "result": "ok"
        },
        {
          "name": "an escaped slash is not a slash",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/a/b",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vYSUyRmIiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ._iGxbjBnwnQzGe6sm0EkeyqlCpm2moVTcHKxG9uJD8nuhqQpCYpCgy1BYwqNrDO3k3_jEJzZiamare0oCrvYBg",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "an unreserved character can be escaped",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vJTZGcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.QirmRoC8GElUOsXTABgzWk-b5qM3f5nO2b9eXwMznR4hrMJrqlfUsq9JKzvBIDHTdc9R3HLWPVFGBndDiqzgBA",
          "result": "ok"
        },
        {
          "name": "no ath",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJodG0iOiJHRVQiLCJodHUiOiJodHRwczovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.AUj3A8H4aedtkr97ri5B4OsRZX_3lm5ZxfgCvAbAdFDU4URvPpuVAcjmjwMbXbZ9jQ1bkyrbNA0rYLsJzaEyBg",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "the ath of another token",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiIyU21LRU5Hd2MxZzMzRXZZWGF4a0d3ODg3eWVrZmwxVHBVOHZQMXN2el9vIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.FU1aNP6vR1ia0Y8avBTxFkLLNa9s85q2YfCU5vjzdLVPCXxisY7reqkzEhEvT5vX82OAg5fCOC5HaPo854cYBw",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "another token with this proof",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "stolen",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "a key that the token is not bound to",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6IlBXSkZ6VElBOTBlRlB2WGRXaVZOUlYwMkkwMnU3aUxCcjhiVUNNYUQ3dTgifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.akEBURLfBUKhbgCfGoso_90ee9oV1nrQnQbnVC6VOmnZA91UQozMrOB5BEJys9tZFbngEtWgzVqdUlwSYYGTCw",
          "result": "invalid_token"
        },
        {
          "name": "a token that is bound to no key",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
          "result": "invalid_token"
        },
        {
          "name": "signed by another key than the jwk",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.Ywpk2OwVZc3lauTS9z4ksj9tOL846QRanRJMj-Yc_B9uRf3AB6Zp08Vfk0OWHubQrj6MRdzNOAnaFYDnPG_zCw",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "typ JWT",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiSldUIn0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.drfcdcLBV1bnpK72JxheIScl8XQADqbeElkjNzQivn7k8D6jKRtk1HYygIYPCaUAdIIJB_Vzy20W3qgSmZRJBQ",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "no typ",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifX0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.iGok-XjgIiDl9Xqxa8swLmMVJrUNZD1tEJKklFuV2vO-4tKT8EI7e8EyQfNbYpqyCExDxNOB74KJq630WJ6CDw",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "no jwk",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0In0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.hccYNd4wvs7Tsrkutpjt_QoSY4OkAJE28on3cSzMmf_M1kEoTriG1-jIFsTFLZwJQy6qF30sWA8LXbAGOo_VCw",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "a jwk with the private key",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "a critical header",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImNyaXQiOlsiZXhwIl0sImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.Dh9PZnXADTTxP_Ds08Ggxgf2s0OejqtzN1y6l8BxRB-zVgJGixbwumGu6s5egcG65kYBosHUbYil8tskgSEVAA",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "alg none",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJub25lIiwidHlwIjoiZHBvcCtqd3QiLCJqd2siOnsia3R5IjoiT0tQIiwiY3J2IjoiRWQyNTUxOSIsIngiOiJuUUY0Z24zV0R3ajNzRDhnX3NrRG4yWEh4RUI3WldTaWx1MmlERkJGdVk0In19.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "alg HS256",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "not a JWT",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "abc",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "too long",
          "now": 1700000000,
          "method": "GET",
          "url": "https://api.example.com/orders",
          "token": "at-1.example.token",
          "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
          "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYSJ9.LjPIymTh9P3EN8PNsT_7IGRLqKh29Y_WFH0b2NGa1pyHHqFrv4iMNCRzE2uIhbiC5U9fKOeVJmpaCAtR9YfoAw",
          "result": "invalid_dpop_proof"
        },
        {
          "name": "RFC 9449 §7.1, call with a token",
          "by": "RFC 9449 §7.1, call with a token",
          "now": 1562262618,
          "method": "GET",
          "url": "https://resource.example.org/protectedresource",
          "token": "Kz~8mXK1EalYznwH-LC-1fBAo.4Ljp~zsPE_NeO.gxU",
          "jkt": "0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I",
          "proof": "eyJ0eXAiOiJkcG9wK2p3dCIsImFsZyI6IkVTMjU2IiwiandrIjp7Imt0eSI6IkVDIiwieCI6Imw4dEZyaHgtMzR0VjNoUklDUkRZOXpDa0RscEJoRjQyVVFVZldWQVdCRnMiLCJ5IjoiOVZFNGpmX09rX282NHpiVFRsY3VOSmFqSG10NnY5VERWclUwQ2R2R1JEQSIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJlMWozVl9iS2ljOC1MQUVCIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9yZXNvdXJjZS5leGFtcGxlLm9yZy9wcm90ZWN0ZWRyZXNvdXJjZSIsImlhdCI6MTU2MjI2MjYxOCwiYXRoIjoiZlVIeU8ycjJaM0RaNTNFc05yV0JiMHhXWG9hTnk1OUlpS0NBcWtzbVFFbyJ9.2oW9RP35yRqzhrtNP86L-Ey71EOptxRimPPToA1plemAgR6pxHF8y6-yqyVnmcw6Fy1dqd-jfxSYoMxhAJpLjA",
          "result": "ok"
        },
        {
          "name": "oauth4webapi 3.8.9 ES256",
          "by": "oauth4webapi 3.8.9 ES256",
          "now": 1797918984,
          "method": "POST",
          "url": "https://api.example.com/mcp",
          "token": "at-1.example.token",
          "jkt": "YVNDZbdRmOtjacnTBydkO41dAfJzpHR-5eVY3XNSdhI",
          "proof": "eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjhSOGZhNHRXZ3pRcUo4YUdfclZpdk5MS3hDeGtNVV9kV0YtY0J1ODhrRVEiLCJ5IjoiUksxSi15S21yX3czN0FKZG5nY0wwUkpYS19GVFk0b0Q4WTVFek8tS2h6ayIsImNydiI6IlAtMjU2In19.eyJpYXQiOjE3OTc5MTg5ODQsImp0aSI6IjFMNV95bXZzNTl5dlVTbnNSTXBVNlZkSHpzQlU3S2Y5RS13TmZ4dTlVQUUiLCJodG0iOiJQT1NUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vbWNwIiwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.SOUYgv1o6Ujww5Hd6aJBYywRiRAzt5NYUNoGiRH8k8n2m1I5-pAhnIdl_PeFB5yKnKym1_UsSHaCH6irOD0K1A",
          "result": "ok"
        },
        {
          "name": "@modelcontextprotocol/client 2.6.0 ES256",
          "by": "@modelcontextprotocol/client 2.6.0 ES256",
          "now": 1797918984,
          "method": "POST",
          "url": "https://api.example.com/mcp",
          "token": "at-1.example.token",
          "jkt": "MWL0J8RlOxFRf7bzIAxFyvCtPSMaIjrry_yEGs3E2vU",
          "proof": "eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjJDUExIM2NVanZKd0ttbFRjc2YyZ2tqcS1WcXo5VkRpZlJkM2ZxYjhhR2siLCJ5IjoiY05Ta1NLbGdMRHJkWno4eFo5T2RkVmFlRWlLV3NYQ0Z1NHdMRjRRajQ1ZyIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJrRTVUX1ZlUVg2Q1c4RVA5b3hPcjhBIiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.g8uILIDnr_hVnGwsHSW5aeYNrK3bSKbucy2hyUk_q20HvBn6K0i23qU6cjYHw8mMyALDznv10ncFzxaMpsUH7Q",
          "result": "ok"
        },
        {
          "name": "@modelcontextprotocol/client 2.6.0 EdDSA",
          "by": "@modelcontextprotocol/client 2.6.0 EdDSA",
          "now": 1797918984,
          "method": "POST",
          "url": "https://api.example.com/mcp",
          "token": "at-1.example.token",
          "jkt": "KlX80rnSzkUUA_d-3Zs4Zwerz4dt1PMl2lkZ5YiQ1cI",
          "proof": "eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Ik9LUCIsImNydiI6IkVkMjU1MTkiLCJ4IjoicnBGcHllQ3QybFpHQUZyOEdLYWJKLUNBVmZpUEpMajNOdjd0OFhDNXZGcyJ9fQ.eyJqdGkiOiJkTmtJVTBrLTNFTEgzSHFyWUMtTVp3IiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.0feNVp-ltyzK5gijfgN9OoUCQd3Gnkz_2ksUP78g0XCm8HrB3Uxa8r4GkiTMzESz0xLkJA893i7OTJLupPEyDQ",
          "result": "ok"
        }
      ],
      "description": "DPoP proofs (RFC 9449). A checker with a window of 300 seconds, no nonce and a fresh replay guard gives result for each case: ok, or the error name of the challenge. jkt is cnf.jkt of the token, empty for a token without cnf. A sender with it and the clock at now writes a header with typ and jwk, and the claims htm, htu, iat, jti, ath.",
      "publicKey": {
        "kty": "OKP",
        "crv": "Ed25519",
        "x": "nQF4gn3WDwj3sD8g_skDn2XHxEB7ZWSilu2iDFBFuY4"
      },
      "targets": [
        {
          "address": "https://api.example.com",
          "htu": "https://api.example.com/"
        },
        {
          "address": "HTTPS://API.Example.com:443/a?b=1#c",
          "htu": "https://api.example.com/a"
        },
        {
          "address": "http://localhost:80/a",
          "htu": "http://localhost/a"
        },
        {
          "address": "http://localhost:8080/a/",
          "htu": "http://localhost:8080/a/"
        },
        {
          "address": "https://api.example.com/a%2Fb/%7e%20x",
          "htu": "https://api.example.com/a%2Fb/~%20x"
        }
      ],
      "thumbprint": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      "token": "at-1.example.token",
      "window": 300
    }
    """)!.AsObject());

    private const string ProofClaims =
        """{"ath":"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0","htm":"GET","htu":"https://api.example.com/orders","iat":1700000000,"jti":"id-1"}""";

    private static JsonObject Generated(JsonObject file)
    {
        var cases = file["cases"]!.AsArray();
        using var key = System.Security.Cryptography.ECDsa.Create(System.Security.Cryptography.ECCurve.NamedCurves.nistP256);
        var jwk = TestKeys.EcJwk(key);
        var thumbprint = ZitadelThumbprint.Of(new(jwk.DeepClone().AsObject(), "ES256"));
        jwk["d"] = System.Buffers.Text.Base64Url.EncodeToString(key.ExportParameters(true).D);
        var exposed = cases.Single(c => c!["name"].Text() == "a jwk with the private key")!;
        exposed["jkt"] = thumbprint;
        exposed["proof"] = TestKeys.Sign(key, $$"""{"alg":"ES256","jwk":{{jwk.ToJsonString()}},"typ":"dpop+jwt"}""", ProofClaims);
        var secret = System.Security.Cryptography.RandomNumberGenerator.GetBytes(32);
        var shared = System.Buffers.Text.Base64Url.EncodeToString(secret);
        cases.Single(c => c!["name"].Text() == "alg HS256")!["proof"] =
            TestKeys.Hmac(secret, $$$"""{"alg":"HS256","typ":"dpop+jwt","jwk":{"kty":"oct","k":"{{{shared}}}"}}""", ProofClaims);
        return file;
    }

    private const long Start = 1_700_000_000;
    private const string Orders = "https://api.example.com/orders";

    // One ES256 key for the class, so that the claims of one test fit its proofs.
    private static readonly IZitadelSigner Signer = ZitadelFakes.Signer();
    private static readonly string Thumbprint = ZitadelThumbprint.Of(Signer.PublicKey());

    private static ZitadelClaims Claims(JsonNode? cnf) => new(new JsonObject { ["cnf"] = cnf }.Element());

    private static ZitadelClaims Bound => Claims(new JsonObject { ["jkt"] = Thumbprint });

    private static ZitadelDPoPChecker Checker(IZitadelClock? clock = null, IReadOnlyList<IZitadelAlgorithm>? algorithms = null,
        ZitadelSealer? nonce = null, bool allowBearer = false, int maxProofsPerUser = 5000) =>
        new(new ZitadelReplayGuard(new ZitadelMemoryCache(clock: clock)), algorithms ?? [.. ZitadelStandardAlgorithms.All],
            nonce: nonce, allowBearer: allowBearer, clock: clock, maxProofsPerUser: maxProofsPerUser);

    // A fresh request with a valid proof of the key of this class.
    private static async Task<HttpRequestMessage> ProvenAsync(IZitadelClock? clock = null, string? nonce = null)
    {
        var request = new HttpRequestMessage(HttpMethod.Get, Orders);
        await new ZitadelDPoPSender(Signer, clock).ProveAsync(request, ZitadelAccessToken.From("at"), nonce);
        return request;
    }

    private static async Task<ZitadelAuthException> RefusalAsync(Task check) => await Assert.ThrowsAsync<ZitadelAuthException>(() => check);

    private static string Header(HttpRequestMessage request, string name) => request.Headers.NonValidated[name].ToString();

    private static JsonObject Part(string jwt, int index) =>
        JsonNode.Parse(System.Buffers.Text.Base64Url.DecodeFromChars(jwt.Split('.')[index]))!.AsObject();

    public class DPoPVectors
    {
        public static TheoryData<int, string> Cases
        {
            get
            {
                var data = new TheoryData<int, string>();
                var cases = DpopData["cases"]!.AsArray();
                for (var index = 0; index < cases.Count; index++)
                {
                    var name = cases[index]!["name"].Text();
                    if (name.Contains("ES256", StringComparison.Ordinal) || name.StartsWith("RFC 9449", StringComparison.Ordinal))
                    {
                        data.Add(index, name);
                    }
                }
                return data;
            }
        }

        private static HttpRequestMessage Incoming(string method, string url, string? token, string? proof)
        {
            var request = new HttpRequestMessage(new HttpMethod(method), url);
            if (!string.IsNullOrEmpty(token)) request.Headers.TryAddWithoutValidation("authorization", $"DPoP {token}");
            if (!string.IsNullOrEmpty(proof)) request.Headers.TryAddWithoutValidation("dpop", proof);
            return request;
        }

        [Theory]

        [MemberData(nameof(Cases))]
        public async Task GivesTheResultForTheCase(int index, string name)
        {
            var file = DpopData;
            var one = file["cases"]![index]!;
            var clock = Support.Clock(one["now"]!.GetValue<long>());
            var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache(clock: clock)),
                algorithms: [.. ZitadelStandardAlgorithms.All], window: TimeSpan.FromSeconds(file["window"]!.GetValue<int>()), clock: clock);
            var claims = Claims(new JsonObject { ["jkt"] = one["jkt"]?.DeepClone() });
            var result = "ok";
            try
            {
                await checker.CheckAsync(Incoming(one["method"].Text(), one["url"].Text(), one["token"]?.GetValue<string>(), one["proof"]?.GetValue<string>()),
                    claims, TestContext.Current.CancellationToken);
            }
            catch (ZitadelAuthException error) { result = error.ServerError ?? error.Code; }
            Assert.True(one["result"].Text() == result, $"{name}: {result}");
        }
    }

    public class DPoPSender
    {
        private static readonly ZitadelFixedClock Clock = Support.Clock(Start);

        [Fact]
        public void NamesItsKeyAndAlgorithm()
        {
            var sender = new ZitadelDPoPSender(Signer, Clock);
            Assert.Equal((Thumbprint, "ES256"), (sender.Thumbprint, sender.Algorithm));
        }

        [Fact]
        public async Task SignsTheMethodTheAddressTheTokenAndTheNonce()
        {
            var sender = new ZitadelDPoPSender(Signer, Clock);
            var file = DpopData;
            var request = new HttpRequestMessage(HttpMethod.Post, "https://API.example.com:443/orders?page=1#x");
            var token = file["token"].Text();
            await sender.ProveAsync(request, ZitadelAccessToken.From(token), "n-1");
            Assert.Equal($"DPoP {token}", Header(request, "authorization"));
            var proof = Header(request, "dpop");
            var header = Part(proof, 0);
            Assert.Equal(("dpop+jwt", "EC"), (header["typ"].Text(), header["jwk"]!["kty"].Text()));
            Assert.False(header["jwk"]!.AsObject().ContainsKey("d"));
            var claims = Part(proof, 1);
            Assert.Equal(("POST", Orders, "n-1"), (claims["htm"].Text(), claims["htu"].Text(), claims["nonce"].Text()));
            Assert.Equal(Start, claims["iat"]!.GetValue<long>());
            Assert.Equal(file["ath"].Text(), claims["ath"].Text());
            // A token request has no token, and each proof has its own ID.
            var again = new HttpRequestMessage(HttpMethod.Post, Orders);
            await sender.ProveAsync(again, null, null);
            var next = Part(Header(again, "dpop"), 1);
            Assert.False(again.Headers.Contains("authorization"));
            Assert.False(next.ContainsKey("ath"));
            Assert.False(next.ContainsKey("nonce"));
            Assert.NotEqual(claims["jti"].Text(), next["jti"].Text());
        }

        [Fact]
        public async Task KeepsTheContractOfAProofSender()
        {
            foreach (var one in ZitadelContracts.ProofSender(() => new ZitadelDPoPSender(Signer))) await one.RunAsync();
        }
    }

    public class DPoPTargets
    {
        private static async Task<string> TargetAsync(string address)
        {
            var request = new HttpRequestMessage(HttpMethod.Get, address);
            await new ZitadelDPoPSender(Signer).ProveAsync(request, null, null);
            return Part(Header(request, "dpop"), 1)["htu"].Text();
        }

        public static TheoryData<int, string> Cases => Support.Rows(DpopData["targets"]!.AsArray());

        [Theory]

        [MemberData(nameof(Cases))]
        public async Task WritesTheAddressAsHtu(int index, string name)
        {
            var one = DpopData["targets"]!.AsArray()[index]!;
            Assert.True(one["htu"].Text() == await TargetAsync(one["address"].Text()), name);
        }

        public static TheoryData<string, string> Escapes => new()
        {
            { "https://a.example/%24%26%2B%3A%3D%40", "https://a.example/$&+:=@" },
            { "https://a.example/!*'();,", "https://a.example/%21%2A%27%28%29%3B%2C" },
            { "https://a.example/%ff%c3%A9", "https://a.example/%FF%C3%A9" },
            { "https://bücher.example:8443/a", "https://xn--bcher-kva.example:8443/a" },
            { "https://[::1]:8443/a", "https://[::1]:8443/a" },
        };

        [Theory]
        [MemberData(nameof(Escapes))]
        public async Task EscapesThePathOfAnAddressAsTheOtherLibrariesDo(string address, string htu) =>
            Assert.Equal(htu, await TargetAsync(address));
    }

    public class DPoPCheckerContract
    {
        [Fact]
        public async Task KeepsTheContractOfAProofChecker()
        {
            foreach (var one in ZitadelContracts.ProofChecker(() => Checker(), Bound, () => ProvenAsync())) await one.RunAsync();
        }
    }

    public class AProofWorksOnce
    {
        [Fact]
        public async Task KeepsAProofUsedForAsLongAsItIsFreshAndNoLongerRefusedOnes()
        {
            var clock = Support.Clock(Start);
            // The client is ahead by the whole window, so the proof stays fresh for two.
            var request = await ProvenAsync(Support.Clock(Start + 300));
            var checker = Checker(clock);
            var other = new HttpRequestMessage(HttpMethod.Put, Orders);
            foreach (var header in request.Headers.NonValidated) other.Headers.TryAddWithoutValidation(header.Key, header.Value);
            await RefusalAsync(checker.CheckAsync(other, Bound));
            await checker.CheckAsync(request, Bound);
            foreach (var later in new[] { 0, 600 })
            {
                clock.Advance(TimeSpan.FromSeconds(later));
                var error = await RefusalAsync(checker.CheckAsync(request, Bound));
                Assert.Equal(("proof_repeated", "invalid_dpop_proof"), (error.Code, error.ServerError));
            }
        }

        private sealed class Down : IZitadelCache
        {
            public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default) => new((string?)null);
            public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default) => default;
            public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) =>
                throw new InvalidOperationException("down");

            public ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota, CancellationToken cancellationToken = default) =>
                throw new InvalidOperationException("down");
        }

        [Fact]
        public async Task FailsClosedWithACacheThatFails()
        {
            var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(new Down()), [.. ZitadelStandardAlgorithms.All]);
            var error = await RefusalAsync(checker.CheckAsync(await ProvenAsync(), Bound));
            Assert.Equal("store_unavailable", error.Code);
        }
    }

    public class AUserHoldsALimitedNumberOfProofs
    {
        private static ZitadelClaims Of(string sub, string client) => new(new JsonObject
        {
            ["cnf"] = new JsonObject { ["jkt"] = Thumbprint },
            ["sub"] = sub,
            ["client_id"] = client,
        }.Element());

        [Fact]
        public async Task RefusesTheNextProofOfThatUserAndClientOnly()
        {
            var one = Checker(maxProofsPerUser: 1);
            var used = await ProvenAsync();
            await one.CheckAsync(used, Of("alice", "web"));
            var error = await RefusalAsync(one.CheckAsync(await ProvenAsync(), Of("alice", "web")));
            Assert.Equal(("proof_limit_reached", 429), (error.Code, error.HttpStatus));
            Assert.Equal("proof_repeated", (await RefusalAsync(one.CheckAsync(used, Of("alice", "web")))).Code);
            await one.CheckAsync(await ProvenAsync(), Of("bob", "web"));
            await one.CheckAsync(await ProvenAsync(), Of("alice", "cli"));
        }

        private static ZitadelClaims Issued(string issuer, string? sub) => new(new JsonObject
        {
            ["cnf"] = new JsonObject { ["jkt"] = Thumbprint },
            ["iss"] = issuer,
            ["sub"] = sub,
            ["client_id"] = "",
        }.Element());

        [Fact]
        public async Task KeepsASeparateLimitForEachIssuer()
        {
            var one = Checker(maxProofsPerUser: 1);
            foreach (var sub in new[] { "alice", null })
            {
                await one.CheckAsync(await ProvenAsync(), Issued("https://a.example", sub));
                var error = await RefusalAsync(one.CheckAsync(await ProvenAsync(), Issued("https://a.example", sub)));
                Assert.Equal("proof_limit_reached", error.Code);
                await one.CheckAsync(await ProvenAsync(), Issued("https://b.example", sub));
            }
        }

        private sealed class Owners : IZitadelCache
        {
            public List<string> Seen { get; } = [];

            public ValueTask<string?> GetAsync(string key, CancellationToken cancellationToken = default) => new((string?)null);
            public ValueTask PutAsync(string key, string value, TimeSpan life, CancellationToken cancellationToken = default) => default;
            public ValueTask<bool> AddIfAbsentAsync(string key, TimeSpan life, CancellationToken cancellationToken = default) => new(true);

            public ValueTask<ZitadelAddOutcome> AddWithinLimitAsync(string key, TimeSpan life, ZitadelQuota quota, CancellationToken cancellationToken = default)
            {
                Seen.Add(quota.Owner);
                return new(ZitadelAddOutcome.Added);
            }
        }

        [Fact]
        public async Task StoresOnlyTheHashOfTheOwner()
        {
            var cache = new Owners();
            var one = new ZitadelDPoPChecker(new ZitadelReplayGuard(cache), [.. ZitadelStandardAlgorithms.All]);
            await one.CheckAsync(await ProvenAsync(), Issued("https://a.example/<é>&\"", "<a>&/é\u2028\b\u0001\"\\"));
            var raw = "[\"sub\",\"https://a.example/<é>&\\\"\",\"<a>&/é\u2028\\b\\u0001\\\"\\\\\",\"\"]";
            var sum = SHA256.HashData(System.Text.Encoding.UTF8.GetBytes(raw));
            var encoded = Convert.ToBase64String(sum).TrimEnd('=').Replace('+', '-').Replace('/', '_');
            Assert.Equal([$"zitadel:replay:owner:{encoded}"], cache.Seen);
        }

        [Fact]
        public async Task CountsTokensWithoutASubjectAgainstTheirKey()
        {
            var one = Checker(maxProofsPerUser: 1);
            await one.CheckAsync(await ProvenAsync(), Bound);
            Assert.Equal("proof_limit_reached", (await RefusalAsync(one.CheckAsync(await ProvenAsync(), Bound))).Code);
            await one.CheckAsync(await ProvenAsync(), Of("alice", "web"));
        }

        [Fact]
        public async Task DoesNotCountARefusedProof()
        {
            var one = Checker(maxProofsPerUser: 1);
            var wrong = await ProvenAsync();
            wrong.Method = HttpMethod.Put;
            await RefusalAsync(one.CheckAsync(wrong, Of("alice", "web")));
            await one.CheckAsync(await ProvenAsync(), Of("alice", "web"));
        }

        [Fact]
        public async Task FreesRoomWhenAProofExpires()
        {
            var clock = Support.Clock(Start);
            var one = Checker(clock, maxProofsPerUser: 1);
            await one.CheckAsync(await ProvenAsync(clock), Of("alice", "web"));
            clock.Advance(TimeSpan.FromSeconds(301));
            await one.CheckAsync(await ProvenAsync(clock), Of("alice", "web"));
        }

        [Fact]
        public void Holds5000ProofsByDefault()
        {
            Assert.Equal(5000, new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache())).MaxProofsPerUser);
            Assert.Equal(7, Checker(maxProofsPerUser: 7).MaxProofsPerUser);
        }
    }

    public class DPoPNonce
    {
        [Fact]
        public async Task AsksForItsOwnNonceAndRenewsItAfterHalfAWindow()
        {
            var clock = Support.Clock(Start);
            var sealer = new ZitadelSealer([ZitadelSecret.From("0123456789abcdef0123456789abcdef")]);
            var checker = Checker(clock, nonce: sealer);
            async Task<IReadOnlyDictionary<string, string>> Ask(string? nonce = null) =>
                await checker.CheckAsync(await ProvenAsync(clock, nonce), Bound);
            static string NonceOf(ZitadelAuthException error) =>
                ((IReadOnlyDictionary<string, string>)error.Data["zitadel.headers"]!)["dpop-nonce"];
            var first = await RefusalAsync(Ask());
            Assert.Equal("use_dpop_nonce", first.ServerError);
            var fresh = NonceOf(first);
            Assert.Equal("1700000000", sealer.Open("dpop-nonce", fresh));
            Assert.False((await Ask(fresh)).ContainsKey("dpop-nonce"));
            Assert.Equal("use_dpop_nonce", (await RefusalAsync(Ask("forged"))).ServerError);
            clock.Advance(TimeSpan.FromSeconds(180));
            Assert.True((await Ask(fresh)).ContainsKey("dpop-nonce"));
            clock.Advance(TimeSpan.FromSeconds(180));
            var expired = await RefusalAsync(Ask(fresh));
            Assert.Equal("use_dpop_nonce", expired.ServerError);
            Assert.NotEmpty(NonceOf(expired));
        }
    }

    public class AProofNeedsOneTokenOfTheDPoPScheme
    {
        [Theory]
        [InlineData("two proofs")]
        [InlineData("bearer")]
        [InlineData("no token")]
        [InlineData("two tokens")]
        public async Task Refuses(string change)
        {
            var request = await ProvenAsync();
            switch (change)
            {
                case "two proofs": request.Headers.TryAddWithoutValidation("dpop", Header(request, "dpop")); break;
                case "bearer":
                    request.Headers.Remove("authorization");
                    request.Headers.TryAddWithoutValidation("authorization", "Bearer at");
                    break;
                case "no token": request.Headers.Remove("authorization"); break;
                default: request.Headers.TryAddWithoutValidation("authorization", "DPoP at"); break;
            }
            await RefusalAsync(Checker().CheckAsync(request, Bound));
        }

        [Fact]
        public async Task RefusesACnfClaimThatIsNoObject() =>
            await RefusalAsync(Checker().CheckAsync(await ProvenAsync(), Claims("x")));

        [Theory]
        [InlineData("Bearer a", "Bearer", "a", false)]
        [InlineData("dpop a", "DPoP", "a", false)]
        [InlineData("DPoP  a", "DPoP", "a", false)]
        [InlineData("Basic a", "", null, false)]
        [InlineData("DPoP", "DPoP", null, true)]
        [InlineData("DPoP a, b", "DPoP", null, true)]
        [InlineData("Basic a, Bearer b", "Bearer", null, true)]
        public void ReadsTheTokenOf(string authorization, string scheme, string? token, bool invalid) =>
            Assert.Equal(new SentToken(scheme, token, invalid), Binding.ReadToken(Get("https://a.example/", ("authorization", authorization))));

        private sealed class Seeing : IZitadelProofChecker
        {
            public string? Url { get; private set; }
            public string? Body { get; private set; }
            public bool BindsKey => false;
            public async Task<IReadOnlyDictionary<string, string>> CheckAsync(HttpRequestMessage request, ZitadelClaims claims,
                CancellationToken cancellationToken = default)
            {
                Url = request.RequestUri!.AbsoluteUri;
                Body = await request.Content!.ReadAsStringAsync(cancellationToken);
                return new Dictionary<string, string>();
            }
        }

        [Fact]
        public async Task GivesACheckerThePublicAddressAndLeavesTheBodyOfTheRequest()
        {
            var request = new HttpRequestMessage(HttpMethod.Post, "http://10.0.0.1:8080/a%2Fb?c=1") { Content = new StringContent("x") };
            var seen = new Seeing();
            await Binding.CheckAsync(request, "https://api.example.com/base", "Bearer", new ZitadelClaims(new JsonObject().Element()), [seen], default);
            Assert.Equal(("https://api.example.com/a%2Fb?c=1", "x"), (seen.Url, seen.Body));
            Assert.Equal("x", await request.Content.ReadAsStringAsync());
        }

        [Fact]
        public void OffersBearerOnlyWithoutADPoPChecker()
        {
            var challenge = new ZitadelChallenge { Error = "invalid_token" };
            var only = Assert.Single(Binding.Challenges(challenge, "DPoP", []));
            Assert.Equal((challenge with { Scheme = "Bearer" }).ToString(), only.ToString());
        }
    }

    public class DPoPConfiguration
    {
        private static ZitadelReplayGuard Replay => new(new ZitadelMemoryCache());

        private sealed class Named(string name) : IZitadelAlgorithm
        {
            public string Name => name;
            public bool Verify(ZitadelPublicKey key, byte[] data, byte[] signature) => false;
        }

        [Theory]
        [InlineData(360)]
        [InlineData(0)]
        public void RefusesAWindow(int seconds) =>
            Field("window", () => new ZitadelDPoPChecker(Replay, window: TimeSpan.FromSeconds(seconds)));

        [Theory]
        [InlineData("none")]
        [InlineData("HS256")]
        [InlineData(null)]
        public void RefusesTheAlgorithm(string? name) =>
            Field("algorithms", () => new ZitadelDPoPChecker(Replay, name is null ? [] : [new Named(name)]));

        [Theory]
        [InlineData(0)]
        [InlineData(-1)]
        public void RefusesALimit(int limit) =>
            Field("maxProofsPerUser", () => new ZitadelDPoPChecker(Replay, maxProofsPerUser: limit));

        [Fact]
        public void NeedsAReplayGuard() => Field("replayGuard", () => new ZitadelDPoPChecker(null!));

        [Fact]
        public async Task AcceptsOnlyItsAlgorithms()
        {
            var es256 = ZitadelStandardAlgorithms.All.Where(a => a.Name == "ES256").ToList();
            var checker = Checker(algorithms: es256, allowBearer: true);
            Assert.True(checker.AllowBearer);
            Assert.True(checker.BindsKey);
            Assert.Equal(["ES256"], checker.Algorithms);
            await checker.CheckAsync(await ProvenAsync(), Bound);
            var others = Checker(algorithms: ZitadelStandardAlgorithms.All.Where(a => a.Name != "ES256").ToList(), allowBearer: true);
            await RefusalAsync(others.CheckAsync(await ProvenAsync(), Bound));
        }

        [Fact]
        public void RefusesASenderKeyForRS256()
        {
            using var rsa = RSA.Create(2048);
            Field("dpop", () => new ZitadelDPoPSender(new ZitadelPemSigner(rsa.ExportPkcs8PrivateKeyPem(), "RS256")));
        }

        [Fact]
        public void RefusesASenderKeyForES384()
        {
            using var key = ECDsa.Create(ECCurve.NamedCurves.nistP384);
            Field("dpop", () => new ZitadelDPoPSender(new ZitadelPemSigner(key.ExportPkcs8PrivateKeyPem(), "ES384")));
        }

        [Fact]
        public void RefusesNoSigner() => Field("dpop", () => new ZitadelDPoPSender(null!));
    }
}
