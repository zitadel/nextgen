import { createPrivateKey, generateKeyPairSync } from "node:crypto";
import { ZitadelAccessToken, ZitadelSealer } from "../../src/credential/credential.ts";
import { ZitadelSecret } from "../../src/credential/token.ts";
import { ZitadelAuthError, ZitadelChallenge } from "../../src/failure/failure.ts";
import { ZitadelPemSigner } from "../../src/jose/jose.ts";
import { ZitadelMemoryCache } from "../../src/port/port.ts";
import {
  bindingChallenges,
  publicRequest,
  readToken,
  ZitadelDPoPChecker,
  ZitadelDPoPSender,
} from "../../src/proof/dpop.ts";
import { ZitadelReplayGuard } from "../../src/proof/replay.ts";
import { proofCheckerContract, proofSenderContract } from "../../src/testkit/contracts.ts";

interface Vector {
  readonly name: string;
  readonly now: number;
  readonly method: string;
  readonly url: string;
  readonly token: string;
  readonly jkt: string;
  readonly proof: string;
  readonly result: string;
}

const file = {
  ath: "SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0",
  cases: [
    {
      name: "a valid proof",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
      result: "ok",
    },
    {
      name: "an ES256 proof",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "m-TMNIgoJKPdmD_emc8_MI0w6-XG02GMSLu193zVNLE",
      proof:
        "eyJhbGciOiJFUzI1NiIsImp3ayI6eyJrdHkiOiJFQyIsImNydiI6IlAtMjU2IiwieCI6IkRWMWpNck12T0wySHktQ3lnWWJRMjlXTmFYVDVRSkZZVWVKYTVwZEJiZ0UiLCJ5IjoiWDg1dmZJWVFua2xuWmNTUGE4d0RGMFdaSWJLcW5UQTk2T1RIUm5FNTYySSJ9LCJ0eXAiOiJkcG9wK2p3dCJ9.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.A67jmgURU2Xqgt-14tyGt7OwJmOm5t8iZ2NDmUqj-75cRTavnxnRl8O6luuKWW4eoSHCZrLKUsVSpDRRvTKM1g",
      result: "ok",
    },
    {
      name: "iat at the start of the window",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5NzAwLCJqdGkiOiJpZC0xIn0.-x4Z8_72jFjooxUTM7-V87VUjA9QzfsV7q6zPQjhB25r6B40QWjhD-NgSRl7NxCyMbJmfF3-_jZQYXaRPlXNBQ",
      result: "ok",
    },
    {
      name: "iat at the end of the window",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAwLCJqdGkiOiJpZC0xIn0.DIUxJ-y80UNom0Hy87avEziWCGkg2cJSD9j73x5HEFoL2WZRy_NCTXYv5cs2U72zeq7OXXCQrdTeLUtPztSXAg",
      result: "ok",
    },
    {
      name: "iat too old",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5Njk5LCJqdGkiOiJpZC0xIn0.FtyecDcJ4pzTXuGtudKDXZZXzZ7lXbxNE5OVVzfHDmMmX1MMhZMGMnUcDdZ5cqiFCRC__R5NzHnKHPI0ruLkBQ",
      result: "invalid_dpop_proof",
    },
    {
      name: "iat too far ahead",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAxLCJqdGkiOiJpZC0xIn0.gs0D6ghvmzm2NV23JT8d7wBv5qCcpSivZ_MtQVN7wJOabXuVYUzlTrT_S7I7JxDz57WHsFo-8N8imwB-eJ_YBQ",
      result: "invalid_dpop_proof",
    },
    {
      name: "no iat",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwianRpIjoiaWQtMSJ9.5I0-uvvILCEnjQCIFFJkP1sK_qyw7hSkR5N-Vh7okyPUI--2hTykgos-cExwFSHPIbq24PBFiIxd23ApldNUDA",
      result: "invalid_dpop_proof",
    },
    {
      name: "iat is text",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoiMTcwMDAwMDAwMCIsImp0aSI6ImlkLTEifQ.npFd5P5DM2ZSnaC9dWQxf-zF6acDbmL-0A0uD3ckDzzUjeKbIgJK60H1Fs2ThmwBipv95E8FqdGCIvfzgpCMBQ",
      result: "invalid_dpop_proof",
    },
    {
      name: "no jti",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwfQ._CrZ2QVOhziK0ZXoAlN_DOsHYiP9B4uDbYr_PF_HANwBeKJVO7l6TeBDnd9uz6mCY7qavPprvDoJWzNIQN77Bg",
      result: "invalid_dpop_proof",
    },
    {
      name: "another method",
      now: 1700000000,
      method: "DELETE",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
      result: "invalid_dpop_proof",
    },
    {
      name: "htm in lower case",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiZ2V0IiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0._Dj_AdJE7tqcPj209HgVvG563pBzjrOehloKqkDDE5W-KaQrhCymhcFNiWjbMkhOY-RYjGinQqPdZ859ijZECQ",
      result: "invalid_dpop_proof",
    },
    {
      name: "another path",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/other",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
      result: "invalid_dpop_proof",
    },
    {
      name: "another host",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9ldmlsLmV4YW1wbGUuY29tL29yZGVycyIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9.ZC7B7UwHhomY6tM8hqjvwrRpbuu5X4Yn47zliI1qGeADMXuIgafEBb3uZQ6VaOUjT4R6IpkzihgJ64p1QBIwBw",
      result: "invalid_dpop_proof",
    },
    {
      name: "another scheme",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cDovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.vpSG4yunb4HRYNybJfayZZPI0GyLRDmqC7v3tiwQsUI50sBgWBNH_SRIUWMpGQEkeYO8aRHed_7eMdZEDBz6AQ",
      result: "invalid_dpop_proof",
    },
    {
      name: "htu with user info",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hQGFwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.MyA1auvJqx1kraJnKhdFiTbVrU5A3R6K-0SsNMFeil8RSpvtOslATy6h0_b2LjHHsCVnZSj79PMC-dB9cbnRDg",
      result: "invalid_dpop_proof",
    },
    {
      name: "htu with query, fragment, default port and capitals",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiSFRUUFM6Ly9BUEkuZXhhbXBsZS5jb206NDQzL29yZGVycz94PTEjeSIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9.cLoEwAX3qAwYCxReEL6WcYDin_xDzIkLtfCTZDLrQxOczLzaaOxbBIXMCmVaG7jPR7i5WJG6Xx08iBXUe-P3Dw",
      result: "ok",
    },
    {
      name: "the query of the request is ignored",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders?page=2",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
      result: "ok",
    },
    {
      name: "an escaped slash is not a slash",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/a/b",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vYSUyRmIiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ._iGxbjBnwnQzGe6sm0EkeyqlCpm2moVTcHKxG9uJD8nuhqQpCYpCgy1BYwqNrDO3k3_jEJzZiamare0oCrvYBg",
      result: "invalid_dpop_proof",
    },
    {
      name: "an unreserved character can be escaped",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vJTZGcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.QirmRoC8GElUOsXTABgzWk-b5qM3f5nO2b9eXwMznR4hrMJrqlfUsq9JKzvBIDHTdc9R3HLWPVFGBndDiqzgBA",
      result: "ok",
    },
    {
      name: "no ath",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJodG0iOiJHRVQiLCJodHUiOiJodHRwczovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.AUj3A8H4aedtkr97ri5B4OsRZX_3lm5ZxfgCvAbAdFDU4URvPpuVAcjmjwMbXbZ9jQ1bkyrbNA0rYLsJzaEyBg",
      result: "invalid_dpop_proof",
    },
    {
      name: "the ath of another token",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiIyU21LRU5Hd2MxZzMzRXZZWGF4a0d3ODg3eWVrZmwxVHBVOHZQMXN2el9vIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.FU1aNP6vR1ia0Y8avBTxFkLLNa9s85q2YfCU5vjzdLVPCXxisY7reqkzEhEvT5vX82OAg5fCOC5HaPo854cYBw",
      result: "invalid_dpop_proof",
    },
    {
      name: "another token with this proof",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "stolen",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
      result: "invalid_dpop_proof",
    },
    {
      name: "a key that the token is not bound to",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6IlBXSkZ6VElBOTBlRlB2WGRXaVZOUlYwMkkwMnU3aUxCcjhiVUNNYUQ3dTgifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.akEBURLfBUKhbgCfGoso_90ee9oV1nrQnQbnVC6VOmnZA91UQozMrOB5BEJys9tZFbngEtWgzVqdUlwSYYGTCw",
      result: "invalid_token",
    },
    {
      name: "a token that is bound to no key",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg",
      result: "invalid_token",
    },
    {
      name: "signed by another key than the jwk",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.Ywpk2OwVZc3lauTS9z4ksj9tOL846QRanRJMj-Yc_B9uRf3AB6Zp08Vfk0OWHubQrj6MRdzNOAnaFYDnPG_zCw",
      result: "invalid_dpop_proof",
    },
    {
      name: "typ JWT",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiSldUIn0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.drfcdcLBV1bnpK72JxheIScl8XQADqbeElkjNzQivn7k8D6jKRtk1HYygIYPCaUAdIIJB_Vzy20W3qgSmZRJBQ",
      result: "invalid_dpop_proof",
    },
    {
      name: "no typ",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifX0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.iGok-XjgIiDl9Xqxa8swLmMVJrUNZD1tEJKklFuV2vO-4tKT8EI7e8EyQfNbYpqyCExDxNOB74KJq630WJ6CDw",
      result: "invalid_dpop_proof",
    },
    {
      name: "no jwk",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0In0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.hccYNd4wvs7Tsrkutpjt_QoSY4OkAJE28on3cSzMmf_M1kEoTriG1-jIFsTFLZwJQy6qF30sWA8LXbAGOo_VCw",
      result: "invalid_dpop_proof",
    },
    {
      name: "a jwk with the private key",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQiLCJkIjoiUWpNZ2JqeGhlVXByb3BJX0F6M3MzUHlwVTFQOVd3cjhWOEZqYUdyQzBFSSJ9LCJ0eXAiOiJkcG9wK2p3dCJ9.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.NBJVS-Tljloj6d4wHlg8JZMtVe4X3F09nkmjLX1szKaTVJ2lmuxGKiTTBAIKt73m7MdLBnrQiv6WwXMcV-H7DQ",
      result: "invalid_dpop_proof",
    },
    {
      name: "a critical header",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImNyaXQiOlsiZXhwIl0sImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.Dh9PZnXADTTxP_Ds08Ggxgf2s0OejqtzN1y6l8BxRB-zVgJGixbwumGu6s5egcG65kYBosHUbYil8tskgSEVAA",
      result: "invalid_dpop_proof",
    },
    {
      name: "alg none",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJub25lIiwidHlwIjoiZHBvcCtqd3QiLCJqd2siOnsia3R5IjoiT0tQIiwiY3J2IjoiRWQyNTUxOSIsIngiOiJuUUY0Z24zV0R3ajNzRDhnX3NrRG4yWEh4RUI3WldTaWx1MmlERkJGdVk0In19.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.",
      result: "invalid_dpop_proof",
    },
    {
      name: "alg HS256",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJIUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Im9jdCIsImsiOiJjMlZqY21WMCJ9fQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.c2ln",
      result: "invalid_dpop_proof",
    },
    {
      name: "not a JWT",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof: "abc",
      result: "invalid_dpop_proof",
    },
    {
      name: "too long",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
      proof:
        "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYSJ9.LjPIymTh9P3EN8PNsT_7IGRLqKh29Y_WFH0b2NGa1pyHHqFrv4iMNCRzE2uIhbiC5U9fKOeVJmpaCAtR9YfoAw",
      result: "invalid_dpop_proof",
    },
    {
      name: "RFC 9449 §7.1, call with a token",
      by: "RFC 9449 §7.1, call with a token",
      now: 1562262618,
      method: "GET",
      url: "https://resource.example.org/protectedresource",
      token: "Kz~8mXK1EalYznwH-LC-1fBAo.4Ljp~zsPE_NeO.gxU",
      jkt: "0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I",
      proof:
        "eyJ0eXAiOiJkcG9wK2p3dCIsImFsZyI6IkVTMjU2IiwiandrIjp7Imt0eSI6IkVDIiwieCI6Imw4dEZyaHgtMzR0VjNoUklDUkRZOXpDa0RscEJoRjQyVVFVZldWQVdCRnMiLCJ5IjoiOVZFNGpmX09rX282NHpiVFRsY3VOSmFqSG10NnY5VERWclUwQ2R2R1JEQSIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJlMWozVl9iS2ljOC1MQUVCIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9yZXNvdXJjZS5leGFtcGxlLm9yZy9wcm90ZWN0ZWRyZXNvdXJjZSIsImlhdCI6MTU2MjI2MjYxOCwiYXRoIjoiZlVIeU8ycjJaM0RaNTNFc05yV0JiMHhXWG9hTnk1OUlpS0NBcWtzbVFFbyJ9.2oW9RP35yRqzhrtNP86L-Ey71EOptxRimPPToA1plemAgR6pxHF8y6-yqyVnmcw6Fy1dqd-jfxSYoMxhAJpLjA",
      result: "ok",
    },
    {
      name: "oauth4webapi 3.8.9 ES256",
      by: "oauth4webapi 3.8.9 ES256",
      now: 1797918984,
      method: "POST",
      url: "https://api.example.com/mcp",
      token: "at-1.example.token",
      jkt: "YVNDZbdRmOtjacnTBydkO41dAfJzpHR-5eVY3XNSdhI",
      proof:
        "eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjhSOGZhNHRXZ3pRcUo4YUdfclZpdk5MS3hDeGtNVV9kV0YtY0J1ODhrRVEiLCJ5IjoiUksxSi15S21yX3czN0FKZG5nY0wwUkpYS19GVFk0b0Q4WTVFek8tS2h6ayIsImNydiI6IlAtMjU2In19.eyJpYXQiOjE3OTc5MTg5ODQsImp0aSI6IjFMNV95bXZzNTl5dlVTbnNSTXBVNlZkSHpzQlU3S2Y5RS13TmZ4dTlVQUUiLCJodG0iOiJQT1NUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vbWNwIiwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.SOUYgv1o6Ujww5Hd6aJBYywRiRAzt5NYUNoGiRH8k8n2m1I5-pAhnIdl_PeFB5yKnKym1_UsSHaCH6irOD0K1A",
      result: "ok",
    },
    {
      name: "@modelcontextprotocol/client 2.6.0 ES256",
      by: "@modelcontextprotocol/client 2.6.0 ES256",
      now: 1797918984,
      method: "POST",
      url: "https://api.example.com/mcp",
      token: "at-1.example.token",
      jkt: "MWL0J8RlOxFRf7bzIAxFyvCtPSMaIjrry_yEGs3E2vU",
      proof:
        "eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjJDUExIM2NVanZKd0ttbFRjc2YyZ2tqcS1WcXo5VkRpZlJkM2ZxYjhhR2siLCJ5IjoiY05Ta1NLbGdMRHJkWno4eFo5T2RkVmFlRWlLV3NYQ0Z1NHdMRjRRajQ1ZyIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJrRTVUX1ZlUVg2Q1c4RVA5b3hPcjhBIiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.g8uILIDnr_hVnGwsHSW5aeYNrK3bSKbucy2hyUk_q20HvBn6K0i23qU6cjYHw8mMyALDznv10ncFzxaMpsUH7Q",
      result: "ok",
    },
    {
      name: "@modelcontextprotocol/client 2.6.0 EdDSA",
      by: "@modelcontextprotocol/client 2.6.0 EdDSA",
      now: 1797918984,
      method: "POST",
      url: "https://api.example.com/mcp",
      token: "at-1.example.token",
      jkt: "KlX80rnSzkUUA_d-3Zs4Zwerz4dt1PMl2lkZ5YiQ1cI",
      proof:
        "eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Ik9LUCIsImNydiI6IkVkMjU1MTkiLCJ4IjoicnBGcHllQ3QybFpHQUZyOEdLYWJKLUNBVmZpUEpMajNOdjd0OFhDNXZGcyJ9fQ.eyJqdGkiOiJkTmtJVTBrLTNFTEgzSHFyWUMtTVp3IiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.0feNVp-ltyzK5gijfgN9OoUCQd3Gnkz_2ksUP78g0XCm8HrB3Uxa8r4GkiTMzESz0xLkJA893i7OTJLupPEyDQ",
      result: "ok",
    },
  ],
  description:
    "DPoP proofs (RFC 9449). A checker with a window of 300 seconds, no nonce and a fresh replay guard gives result for each case: ok, or the error name of the challenge. jkt is cnf.jkt of the token, empty for a token without cnf. privateKey signs the valid cases; a sender with it and the clock at now writes a header with typ and jwk, and the claims htm, htu, iat, jti, ath.",
  privateKey: {
    kty: "OKP",
    crv: "Ed25519",
    x: "nQF4gn3WDwj3sD8g_skDn2XHxEB7ZWSilu2iDFBFuY4",
    d: "QjMgbjxheUpropI_Az3s3PypU1P9Wwr8V8FjaGrC0EI",
  },
  publicKey: {
    kty: "OKP",
    crv: "Ed25519",
    x: "nQF4gn3WDwj3sD8g_skDn2XHxEB7ZWSilu2iDFBFuY4",
  },
  targets: [
    {
      address: "https://api.example.com",
      htu: "https://api.example.com/",
    },
    {
      address: "HTTPS://API.Example.com:443/a?b=1#c",
      htu: "https://api.example.com/a",
    },
    {
      address: "http://localhost:80/a",
      htu: "http://localhost/a",
    },
    {
      address: "http://localhost:8080/a/",
      htu: "http://localhost:8080/a/",
    },
    {
      address: "https://api.example.com/a%2Fb/%7e%20x",
      htu: "https://api.example.com/a%2Fb/~%20x",
    },
  ],
  thumbprint: "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
  token: "at-1.example.token",
  window: 300,
} as {
  readonly privateKey: Record<string, string>;
  readonly thumbprint: string;
  readonly token: string;
  readonly ath: string;
  readonly cases: readonly Vector[];
  readonly targets: readonly { readonly address: string; readonly htu: string }[];
};

const vectorPem = createPrivateKey({ key: file.privateKey, format: "jwk" }).export({
  type: "pkcs8",
  format: "pem",
}) as string;

const vectorSigner = new ZitadelPemSigner(vectorPem, { algorithm: "EdDSA" });

const at = (seconds: number) => ({ now: () => new Date(seconds * 1000) });
const system = { now: () => new Date() };

function checker(
  clock: { now(): Date } = system,
  options: Omit<ConstructorParameters<typeof ZitadelDPoPChecker>[1], "clock"> = {},
) {
  return new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache({ clock })), {
    clock,
    ...options,
  });
}

const boundTo = (jkt: string) => (jkt === "" ? {} : { cnf: { jkt } });
const claims = boundTo(file.thumbprint);

function incoming(method: string, url: string, token: string, proof: string): Request {
  return new Request(url, { method, headers: { authorization: `DPoP ${token}`, dpop: proof } });
}

// A fresh request with a valid proof of the key of the vectors.
function proven(clock: { now(): Date } = system, nonce?: string): Promise<Request> {
  return new ZitadelDPoPSender(vectorSigner, { clock }).prove(
    new Request("https://api.example.com/orders"),
    ZitadelAccessToken.from("at"),
    nonce,
  );
}

async function refusal(check: Promise<unknown>): Promise<ZitadelAuthError & { headers?: Headers }> {
  const error = await check.then(
    () => undefined,
    (thrown: unknown) => thrown,
  );
  expect(ZitadelAuthError.is(error)).toBe(true);
  return error as ZitadelAuthError & { headers?: Headers };
}

const part = (jwt: string, index: number) =>
  JSON.parse(Buffer.from(jwt.split(".")[index] as string, "base64url").toString()) as Record<
    string,
    unknown
  >;

describe("DPoPVectors", () => {
  it.each(file.cases)("gives $result for $name", async (one) => {
    const check = checker(at(one.now)).check(
      incoming(one.method, one.url, one.token, one.proof),
      boundTo(one.jkt),
    );
    const got = await check.then(
      () => "ok",
      (error: ZitadelAuthError) => error.serverError,
    );
    expect(got).toBe(one.result);
  });
});

describe("DPoPSender", () => {
  const clock = at(1_700_000_000);

  it("names its key and algorithm", async () => {
    const sender = new ZitadelDPoPSender(vectorSigner, { clock });
    await expect(sender.thumbprint()).resolves.toBe(file.thumbprint);
    await expect(sender.algorithm()).resolves.toBe("EdDSA");
  });

  it("signs the method, the address, the token and the nonce", async () => {
    const sender = new ZitadelDPoPSender(vectorSigner, { clock });
    const request = new Request("https://API.example.com:443/orders?page=1#x", { method: "POST" });
    const token = ZitadelAccessToken.from(file.token);
    const out = await sender.prove(request, token, "n-1");
    expect(request.headers.get("dpop")).toBeNull();
    expect(out.headers.get("authorization")).toBe(`DPoP ${file.token}`);
    const proof = out.headers.get("dpop") as string;
    expect(part(proof, 0)).toMatchObject({ typ: "dpop+jwt", jwk: { kty: "OKP" } });
    expect(part(proof, 0).jwk).not.toHaveProperty("d");
    expect(part(proof, 1)).toMatchObject({
      htm: "POST",
      htu: "https://api.example.com/orders",
      iat: 1_700_000_000,
      ath: file.ath,
      nonce: "n-1",
    });
    // A token request has no token, and each proof has its own ID.
    const again = await sender.prove(request, undefined, undefined);
    const next = part(again.headers.get("dpop") as string, 1);
    expect(again.headers.get("authorization")).toBeNull();
    expect(next).not.toHaveProperty("ath");
    expect(next).not.toHaveProperty("nonce");
    expect(next.jti).not.toBe(part(proof, 1).jti);
  });

  it.each(proofSenderContract(() => new ZitadelDPoPSender(vectorSigner)))("$name", ({ run }) =>
    run(),
  );
});

describe("DPoPTargets", () => {
  it.each(file.targets)("writes $address as $htu", async ({ address, htu }) => {
    const out = await new ZitadelDPoPSender(vectorSigner).prove(
      new Request(address),
      undefined,
      undefined,
    );
    expect(part(out.headers.get("dpop") as string, 1).htu).toBe(htu);
  });

  it.each([
    ["https://a.example/%24%26%2B%3A%3D%40", "https://a.example/$&+:=@"],
    ["https://a.example/!*'();,", "https://a.example/%21%2A%27%28%29%3B%2C"],
    ["https://a.example/%ff%c3%A9", "https://a.example/%FF%C3%A9"],
  ])("escapes the path of %s as the other libraries do", async (address, htu) => {
    const out = await new ZitadelDPoPSender(vectorSigner).prove(
      new Request(address),
      undefined,
      undefined,
    );
    expect(part(out.headers.get("dpop") as string, 1).htu).toBe(htu);
  });
});

describe("DPoPCheckerContract", () => {
  it.each(
    proofCheckerContract(
      () => checker(),
      claims,
      () => proven(),
    ),
  )("$name", ({ run }) => run());
});

describe("AProofWorksOnce", () => {
  it("keeps a proof used for as long as it is fresh, and no longer refused ones", async () => {
    let seconds = 1_700_000_000;
    const clock = { now: () => new Date(seconds * 1000) };
    // The client is ahead by the whole window, so the proof stays fresh for two.
    const request = await proven(at(1_700_000_300));
    const one = checker(clock);
    await refusal(one.check(new Request(request, { method: "PUT" }), claims));
    await expect(one.check(request, claims)).resolves.toBeInstanceOf(Headers);
    for (const later of [0, 600]) {
      seconds = 1_700_000_000 + later;
      const error = await refusal(one.check(request, claims));
      expect(error.code).toBe("proof_repeated");
      expect(error.serverError).toBe("invalid_dpop_proof");
    }
  });

  it("fails closed with a cache that fails", async () => {
    const cache = new ZitadelMemoryCache();
    cache.addIfAbsent = () => Promise.reject(new Error("down"));
    const down = new ZitadelDPoPChecker(new ZitadelReplayGuard(cache));
    const error = await refusal(down.check(await proven(), claims));
    expect(error.code).toBe("store_unavailable");
  });
});

describe("DPoPNonce", () => {
  it("asks for its own nonce and renews it after half a window", async () => {
    let seconds = 1_700_000_000;
    const clock = { now: () => new Date(seconds * 1000) };
    const sealer = new ZitadelSealer([ZitadelSecret.from("0123456789abcdef0123456789abcdef")]);
    const one = checker(clock, { nonce: sealer });
    const ask = async (nonce?: string) => one.check(await proven(clock, nonce), claims);
    const first = await refusal(ask());
    expect(first.serverError).toBe("use_dpop_nonce");
    const fresh = first.headers?.get("dpop-nonce") as string;
    await expect(sealer.open("dpop-nonce", fresh)).resolves.toBe("1700000000");
    expect((await ask(fresh)).get("dpop-nonce")).toBeNull();
    expect((await refusal(ask("forged"))).serverError).toBe("use_dpop_nonce");
    seconds += 180;
    expect((await ask(fresh)).get("dpop-nonce")).not.toBeNull();
    seconds += 180;
    const expired = await refusal(ask(fresh));
    expect(expired.serverError).toBe("use_dpop_nonce");
    expect(expired.headers?.get("dpop-nonce")).not.toBeNull();
  });
});

describe("AProofNeedsOneTokenOfTheDPoPScheme", () => {
  it.each([
    ["two proofs", (h: Headers) => h.append("dpop", h.get("dpop") as string)],
    ["bearer", (h: Headers) => h.set("authorization", "Bearer at")],
    ["no token", (h: Headers) => h.delete("authorization")],
    ["two tokens", (h: Headers) => h.append("authorization", "DPoP at")],
  ])("refuses %s", async (_name, change) => {
    const request = await proven();
    change(request.headers);
    await refusal(checker().check(request, claims));
  });

  it("refuses a cnf claim that is no object", async () => {
    await refusal(checker().check(await proven(), { cnf: "x" }));
  });

  it.each([
    ["Bearer a", { scheme: "Bearer", token: "a" }],
    ["dpop a", { scheme: "DPoP", token: "a" }],
    ["DPoP  a", { scheme: "DPoP", token: "a" }],
    ["Basic a", { scheme: "" }],
    ["DPoP", { scheme: "DPoP", invalid: true }],
    ["DPoP a, b", { scheme: "DPoP", invalid: true }],
    ["Basic a, Bearer b", { scheme: "Bearer", invalid: true }],
  ])("reads the token of %s", (authorization, want) => {
    const request = new Request("https://a.example/", { headers: { authorization } });
    expect(readToken(request)).toEqual(want);
  });

  it("gives a checker the public address and leaves the body of the request", async () => {
    const request = new Request("http://10.0.0.1:8080/a%2Fb?c=1", { method: "POST", body: "x" });
    const seen = publicRequest(request, "https://api.example.com/base", true);
    expect(seen.url).toBe("https://api.example.com/a%2Fb?c=1");
    await expect(seen.text()).resolves.toBe("x");
    await expect(request.text()).resolves.toBe("x");
    const used = publicRequest(request, "https://api.example.com", true);
    expect(used.bodyUsed).toBe(true);
  });

  it("offers Bearer only without a DPoP checker", () => {
    const [only, ...rest] = bindingChallenges({ error: "invalid_token" }, "DPoP", []);
    expect(rest).toEqual([]);
    expect(String(only)).toBe(String(new ZitadelChallenge({ error: "invalid_token" })));
  });
});

describe("DPoPConfiguration", () => {
  const replay = new ZitadelReplayGuard(new ZitadelMemoryCache());

  it.each([
    ["a wide window", { windowSeconds: 360 }],
    ["no window", { windowSeconds: 0 }],
    ["none", { algorithms: ["none"] }],
    ["a shared secret", { algorithms: ["HS256"] }],
    ["no algorithm", { algorithms: [] }],
    ["no sealer", { nonce: {} as ZitadelSealer }],
  ])("refuses %s", (_name, options) => {
    expect(() => new ZitadelDPoPChecker(replay, options)).toThrow("config_invalid");
  });

  it("needs a replay guard", () => {
    expect(() => new ZitadelDPoPChecker(undefined as never)).toThrow("replayGuard");
  });

  it("accepts only its algorithms", async () => {
    const one = checker(system, { algorithms: ["ES256"], allowBearer: true });
    expect([one.allowBearer, one.algorithms, one.bindsKey]).toEqual([true, ["ES256"], true]);
    await refusal(one.check(await proven(), claims));
  });

  it.each(["RS256", "ES384"])("refuses a sender key for %s", async (algorithm) => {
    const { privateKey } =
      algorithm === "RS256"
        ? generateKeyPairSync("rsa", { modulusLength: 2048 })
        : generateKeyPairSync("ec", { namedCurve: "P-384" });
    const pem = privateKey.export({ type: "pkcs8", format: "pem" }) as string;
    const read = await ZitadelPemSigner.fromPem(pem, { algorithm });
    expect(() => new ZitadelDPoPSender(read)).toThrow("dpop");
    // A key that is read on the first use is refused then.
    const later = new ZitadelDPoPSender(new ZitadelPemSigner(pem, { algorithm }));
    await expect(later.thumbprint()).rejects.toThrow("dpop");
  });

  it("refuses no signer", () => {
    expect(() => new ZitadelDPoPSender(undefined as never)).toThrow("dpop");
  });
});
