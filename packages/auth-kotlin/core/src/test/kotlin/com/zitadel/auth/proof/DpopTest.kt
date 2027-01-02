package com.zitadel.auth.proof

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.jose.ZitadelPemSigner
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.jose.ZitadelThumbprint
import com.zitadel.auth.port.ZitadelAddOutcome
import com.zitadel.auth.port.ZitadelCache
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelMemoryCache
import com.zitadel.auth.port.ZitadelQuota
import java.net.URI
import java.security.KeyPair
import java.security.KeyPairGenerator
import java.security.MessageDigest
import java.security.PrivateKey
import java.security.SecureRandom
import java.security.Signature
import java.security.spec.ECGenParameterSpec
import java.time.Duration
import java.time.Instant
import java.util.Base64
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import org.junit.jupiter.api.Nested

class DpopTest {
    private companion object {
        const val DPOP_CASES =
            "[{\"name\":\"a valid proof\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com" +
                "/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\"," +
                "\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdq" +
                "M3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZ" +
                "mh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb" +
                "3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbb" +
                "hMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg\",\"result\":\"ok\"},{\"name\":\"an ES256 proof\",\"now\":1700" +
                "000000,\"method\":\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.example.token" +
                "\",\"jkt\":\"m-TMNIgoJKPdmD_emc8_MI0w6-XG02GMSLu193zVNLE\",\"proof\":\"eyJhbGciOiJFUzI1NiIsImp3ayI6e" +
                "yJrdHkiOiJFQyIsImNydiI6IlAtMjU2IiwieCI6IkRWMWpNck12T0wySHktQ3lnWWJRMjlXTmFYVDVRSkZZVWVKYTVwZEJiZ0UiL" +
                "CJ5IjoiWDg1dmZJWVFua2xuWmNTUGE4d0RGMFdaSWJLcW5UQTk2T1RIUm5FNTYySSJ9LCJ0eXAiOiJkcG9wK2p3dCJ9.eyJhdGgi" +
                "OiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9h" +
                "cGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.A67jmgURU2Xqgt-14tyGt7OwJmOm" +
                "5t8iZ2NDmUqj-75cRTavnxnRl8O6luuKWW4eoSHCZrLKUsVSpDRRvTKM1g\",\"result\":\"ok\"},{\"name\":\"iat at t" +
                "he start of the window\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com/ord" +
                "ers\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"pro" +
                "of\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEO" +
                "Gdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MF" +
                "JIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZX" +
                "JzIiwiaWF0IjoxNjk5OTk5NzAwLCJqdGkiOiJpZC0xIn0.-x4Z8_72jFjooxUTM7-V87VUjA9QzfsV7q6zPQjhB25r6B40QWjhD-" +
                "NgSRl7NxCyMbJmfF3-_jZQYXaRPlXNBQ\",\"result\":\"ok\"},{\"name\":\"iat at the end of the window\",\"n" +
                "ow\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.examp" +
                "le.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsI" +
                "mp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUya" +
                "URGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraG" +
                "xfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAwLC" +
                "JqdGkiOiJpZC0xIn0.DIUxJ-y80UNom0Hy87avEziWCGkg2cJSD9j73x5HEFoL2WZRy_NCTXYv5cs2U72zeq7OXXCQrdTeLUtPzt" +
                "SXAg\",\"result\":\"ok\"},{\"name\":\"iat too old\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"" +
                "https://api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKt" +
                "lvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5Ii" +
                "wieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGg" +
                "iOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9" +
                "hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5Njk5LCJqdGkiOiJpZC0xIn0.FtyecDcJ4pzTXuGtudKDXZZXzZ7" +
                "lXbxNE5OVVzfHDmMmX1MMhZMGMnUcDdZ5cqiFCRC__R5NzHnKHPI0ruLkBQ\",\"result\":\"invalid_dpop_proof\"},{\"" +
                "name\":\"iat too far ahead\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com" +
                "/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\"," +
                "\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdq" +
                "M3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZ" +
                "mh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb" +
                "3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAxLCJqdGkiOiJpZC0xIn0.gs0D6ghvmzm2NV23JT8d7wBv5qCcpSivZ_MtQVN7wJOabXuVY" +
                "UzlTrT_S7I7JxDz57WHsFo-8N8imwB-eJ_YBQ\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"no iat\",\"no" +
                "w\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.exampl" +
                "e.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsIm" +
                "p3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaU" +
                "RGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGx" +
                "fa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwianRpIjoiaWQtMSJ9.5I0-uv" +
                "vILCEnjQCIFFJkP1sK_qyw7hSkR5N-Vh7okyPUI--2hTykgos-cExwFSHPIbq24PBFiIxd23ApldNUDA\",\"result\":\"inva" +
                "lid_dpop_proof\"},{\"name\":\"iat is text\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https://" +
                "api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6f" +
                "QzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im" +
                "5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1B" +
                "DdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXh" +
                "hbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoiMTcwMDAwMDAwMCIsImp0aSI6ImlkLTEifQ.npFd5P5DM2ZSnaC9dWQxf-zF6acDbmL-" +
                "0A0uD3ckDzzUjeKbIgJK60H1Fs2ThmwBipv95E8FqdGCIvfzgpCMBQ\",\"result\":\"invalid_dpop_proof\"},{\"name" +
                "\":\"no jti\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com/orders\",\"tok" +
                "en\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJh" +
                "bGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJY" +
                "SHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1Z" +
                "U9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0I" +
                "joxNzAwMDAwMDAwfQ._CrZ2QVOhziK0ZXoAlN_DOsHYiP9B4uDbYr_PF_HANwBeKJVO7l6TeBDnd9uz6mCY7qavPprvDoJWzNIQN" +
                "77Bg\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"another method\",\"now\":1700000000,\"method\"" +
                ":\"DELETE\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"Db" +
                "M95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1Ai" +
                "LCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoi" +
                "ZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUI" +
                "iwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7" +
                "VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg\",\"result\":\"inv" +
                "alid_dpop_proof\"},{\"name\":\"htm in lower case\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"h" +
                "ttps://api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtl" +
                "vy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5Iiw" +
                "ieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgi" +
                "OiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiZ2V0IiwiaHR1IjoiaHR0cHM6Ly9h" +
                "cGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0._Dj_AdJE7tqcPj209HgVvG563pBz" +
                "jrOehloKqkDDE5W-KaQrhCymhcFNiWjbMkhOY-RYjGinQqPdZ859ijZECQ\",\"result\":\"invalid_dpop_proof\"},{\"n" +
                "ame\":\"another path\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com/other" +
                "\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof" +
                "\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGd" +
                "fc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJI" +
                "ODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJz" +
                "IiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0" +
                "N1KBuiTn8N7LXNY4hONRRXHhrqkjBg\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"another host\",\"now" +
                "\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.example" +
                ".token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp" +
                "3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaUR" +
                "GQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxf" +
                "a2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9ldmlsLmV4YW1wbGUuY29tL29yZGVycyIsImlhdCI6MTcwMDAwMDAwMCwi" +
                "anRpIjoiaWQtMSJ9.ZC7B7UwHhomY6tM8hqjvwrRpbuu5X4Yn47zliI1qGeADMXuIgafEBb3uZQ6VaOUjT4R6IpkzihgJ64p1QBI" +
                "wBw\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"another scheme\",\"now\":1700000000,\"method\":" +
                "\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95p" +
                "pF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJj" +
                "cnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBv" +
                "cCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwia" +
                "HR1IjoiaHR0cDovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.vpSG4yunb4" +
                "HRYNybJfayZZPI0GyLRDmqC7v3tiwQsUI50sBgWBNH_SRIUWMpGQEkeYO8aRHed_7eMdZEDBz6AQ\",\"result\":\"invalid_" +
                "dpop_proof\"},{\"name\":\"htu with user info\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https" +
                "://api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m" +
                "_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI" +
                "6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJT" +
                "V1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hQGFw" +
                "aS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.MyA1auvJqx1kraJnKhdFiTbVrU5A3" +
                "R6K-0SsNMFeil8RSpvtOslATy6h0_b2LjHHsCVnZSj79PMC-dB9cbnRDg\",\"result\":\"invalid_dpop_proof\"},{\"na" +
                "me\":\"htu with query, fragment, default port and capitals\",\"now\":1700000000,\"method\":\"GET\"," +
                "\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P3" +
                "4i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJF" +
                "ZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3Qi" +
                "fQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiS" +
                "FRUUFM6Ly9BUEkuZXhhbXBsZS5jb206NDQzL29yZGVycz94PTEjeSIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9.cLoE" +
                "wAX3qAwYCxReEL6WcYDin_xDzIkLtfCTZDLrQxOczLzaaOxbBIXMCmVaG7jPR7i5WJG6Xx08iBXUe-P3Dw\",\"result\":\"ok" +
                "\"},{\"name\":\"the query of the request is ignored\",\"now\":1700000000,\"method\":\"GET\",\"url\":" +
                "\"https://api.example.com/orders?page=2\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34" +
                "i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZ" +
                "DI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3Qif" +
                "Q.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaH" +
                "R0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5W" +
                "KqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg\",\"result\":\"ok\"},{\"name\":" +
                "\"an escaped slash is not a slash\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https://api.exam" +
                "ple.com/a/b\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU" +
                "\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXR" +
                "HdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYT" +
                "FaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb2" +
                "0vYSUyRmIiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ._iGxbjBnwnQzGe6sm0EkeyqlCpm2moVTcHKxG9uJD8nuhqQ" +
                "pCYpCgy1BYwqNrDO3k3_jEJzZiamare0oCrvYBg\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"an unreserv" +
                "ed character can be escaped\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.co" +
                "m/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\"," +
                "\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdq" +
                "M3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZ" +
                "mh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vJ" +
                "TZGcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.QirmRoC8GElUOsXTABgzWk-b5qM3f5nO2b9eXwMznR4hrM" +
                "JrqlfUsq9JKzvBIDHTdc9R3HLWPVFGBndDiqzgBA\",\"result\":\"ok\"},{\"name\":\"no ath\",\"now\":170000000" +
                "0,\"method\":\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.example.token\",\"j" +
                "kt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHk" +
                "iOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSw" +
                "idHlwIjoiZHBvcCtqd3QifQ.eyJodG0iOiJHRVQiLCJodHUiOiJodHRwczovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQi" +
                "OjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.AUj3A8H4aedtkr97ri5B4OsRZX_3lm5ZxfgCvAbAdFDU4URvPpuVAcjmjwMbXbZ9j" +
                "Q1bkyrbNA0rYLsJzaEyBg\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"the ath of another token\",\"" +
                "now\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.exam" +
                "ple.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIs" +
                "Imp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUy" +
                "aURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiIyU21LRU5Hd2MxZzMzRXZZWGF4a0d3ODg3eWVrZmwxVHBVOHZQM" +
                "XN2el9vIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwL" +
                "CJqdGkiOiJpZC0xIn0.FU1aNP6vR1ia0Y8avBTxFkLLNa9s85q2YfCU5vjzdLVPCXxisY7reqkzEhEvT5vX82OAg5fCOC5HaPo85" +
                "4cYBw\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"another token with this proof\",\"now\":17000" +
                "00000,\"method\":\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"stolen\",\"jkt\":\"D" +
                "bM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1A" +
                "iLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjo" +
                "iZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VU" +
                "IiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh" +
                "7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg\",\"result\":\"in" +
                "valid_dpop_proof\"},{\"name\":\"a key that the token is not bound to\",\"now\":1700000000,\"method\"" +
                ":\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95" +
                "ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJ" +
                "jcnYiOiJFZDI1NTE5IiwieCI6IlBXSkZ6VElBOTBlRlB2WGRXaVZOUlYwMkkwMnU3aUxCcjhiVUNNYUQ3dTgifSwidHlwIjoiZHB" +
                "vcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwi" +
                "aHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.akEBURLf" +
                "BUKhbgCfGoso_90ee9oV1nrQnQbnVC6VOmnZA91UQozMrOB5BEJys9tZFbngEtWgzVqdUlwSYYGTCw\",\"result\":\"invali" +
                "d_token\"},{\"name\":\"a token that is bound to no key\",\"now\":1700000000,\"method\":\"GET\",\"url" +
                "\":\"https://api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"\",\"proof\":\"eyJh" +
                "bGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJY" +
                "SHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1Z" +
                "U9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0I" +
                "joxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8" +
                "N7LXNY4hONRRXHhrqkjBg\",\"result\":\"invalid_token\"},{\"name\":\"signed by another key than the jwk" +
                "\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1" +
                ".example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZER" +
                "TQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1N" +
                "pbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4" +
                "cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAw" +
                "MDAwLCJqdGkiOiJpZC0xIn0.Ywpk2OwVZc3lauTS9z4ksj9tOL846QRanRJMj-Yc_B9uRf3AB6Zp08Vfk0OWHubQrj6MRdzNOAna" +
                "FYDnPG_zCw\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"typ JWT\",\"now\":1700000000,\"method\":" +
                "\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95p" +
                "pF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJj" +
                "cnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiSldU" +
                "In0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1Ijoi" +
                "aHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.drfcdcLBV1bnpK72" +
                "JxheIScl8XQADqbeElkjNzQivn7k8D6jKRtk1HYygIYPCaUAdIIJB_Vzy20W3qgSmZRJBQ\",\"result\":\"invalid_dpop_p" +
                "roof\"},{\"name\":\"no typ\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com" +
                "/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\"," +
                "\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdq" +
                "M3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifX0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZP" +
                "RFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAw" +
                "MDAwMDAwLCJqdGkiOiJpZC0xIn0.iGok-XjgIiDl9Xqxa8swLmMVJrUNZD1tEJKklFuV2vO-4tKT8EI7e8EyQfNbYpqyCExDxNOB" +
                "74KJq630WJ6CDw\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"no jwk\",\"now\":1700000000,\"method" +
                "\":\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM" +
                "95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0In0.e" +
                "yJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0c" +
                "HM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.hccYNd4wvs7Tsrkutpjt_" +
                "QoSY4OkAJE28on3cSzMmf_M1kEoTriG1-jIFsTFLZwJQy6qF30sWA8LXbAGOo_VCw\",\"result\":\"invalid_dpop_proof" +
                "\"},{\"name\":\"a jwk with the private key\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https:/" +
                "/api.example.com/orders\",\"token\":\"at-1.example.token\",\"result\":\"invalid_dpop_proof\"},{\"nam" +
                "e\":\"a critical header\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com/or" +
                "ders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"pr" +
                "oof\":\"eyJhbGciOiJFZERTQSIsImNyaXQiOlsiZXhwIl0sImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6" +
                "Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV" +
                "1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZ" +
                "XhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.Dh9PZnXADTTxP_Ds08Ggxgf2s0OejqtzN" +
                "1y6l8BxRB-zVgJGixbwumGu6s5egcG65kYBosHUbYil8tskgSEVAA\",\"result\":\"invalid_dpop_proof\"},{\"name\"" +
                ":\"alg none\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com/orders\",\"tok" +
                "en\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJh" +
                "bGciOiJub25lIiwidHlwIjoiZHBvcCtqd3QiLCJqd2siOnsia3R5IjoiT0tQIiwiY3J2IjoiRWQyNTUxOSIsIngiOiJuUUY0Z24z" +
                "V0R3ajNzRDhnX3NrRG4yWEh4RUI3WldTaWx1MmlERkJGdVk0In19.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9" +
                "BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0Ijo" +
                "xNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"alg HS256\",\"now" +
                "\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.example" +
                ".token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"result\":\"invalid_dpop_proof\"}," +
                "{\"name\":\"not a JWT\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com/orde" +
                "rs\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proo" +
                "f\":\"abc\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"too long\",\"now\":1700000000,\"method\":" +
                "\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95p" +
                "pF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJj" +
                "cnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBv" +
                "cCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwia" +
                "HR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhY" +
                "WFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYSJ9.LjPIymTh9P3EN8PNsT_7IGRLqKh29Y_WFH0b2NGa1pyHHqFr" +
                "v4iMNCRzE2uIhbiC5U9fKOeVJmpaCAtR9YfoAw\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"RFC 9449 " +
                "\u00a77.1, call with a token\",\"by\":\"RFC 9449 \u00a77.1, call with a token\",\"now\":1562262618," +
                "\"method\":\"GET\",\"url\":\"https://resource.example.org/protectedresource\",\"token\":\"Kz~8mXK1Ea" +
                "lYznwH-LC-1fBAo.4Ljp~zsPE_NeO.gxU\",\"jkt\":\"0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I\",\"proof" +
                "\":\"eyJ0eXAiOiJkcG9wK2p3dCIsImFsZyI6IkVTMjU2IiwiandrIjp7Imt0eSI6IkVDIiwieCI6Imw4dEZyaHgtMzR0VjNoUkl" +
                "DUkRZOXpDa0RscEJoRjQyVVFVZldWQVdCRnMiLCJ5IjoiOVZFNGpmX09rX282NHpiVFRsY3VOSmFqSG10NnY5VERWclUwQ2R2R1J" +
                "EQSIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJlMWozVl9iS2ljOC1MQUVCIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9yZX" +
                "NvdXJjZS5leGFtcGxlLm9yZy9wcm90ZWN0ZWRyZXNvdXJjZSIsImlhdCI6MTU2MjI2MjYxOCwiYXRoIjoiZlVIeU8ycjJaM0RaNT" +
                "NFc05yV0JiMHhXWG9hTnk1OUlpS0NBcWtzbVFFbyJ9.2oW9RP35yRqzhrtNP86L-Ey71EOptxRimPPToA1plemAgR6pxHF8y6-yq" +
                "yVnmcw6Fy1dqd-jfxSYoMxhAJpLjA\",\"result\":\"ok\"},{\"name\":\"oauth4webapi 3.8.9 ES256\",\"by\":\"o" +
                "auth4webapi 3.8.9 ES256\",\"now\":1797918984,\"method\":\"POST\",\"url\":\"https://api.example.com/m" +
                "cp\",\"token\":\"at-1.example.token\",\"jkt\":\"YVNDZbdRmOtjacnTBydkO41dAfJzpHR-5eVY3XNSdhI\",\"proo" +
                "f\":\"eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjhSOGZhNHRXZ3pRcUo4YU" +
                "dfclZpdk5MS3hDeGtNVV9kV0YtY0J1ODhrRVEiLCJ5IjoiUksxSi15S21yX3czN0FKZG5nY0wwUkpYS19GVFk0b0Q4WTVFek8tS2" +
                "h6ayIsImNydiI6IlAtMjU2In19.eyJpYXQiOjE3OTc5MTg5ODQsImp0aSI6IjFMNV95bXZzNTl5dlVTbnNSTXBVNlZkSHpzQlU3S" +
                "2Y5RS13TmZ4dTlVQUUiLCJodG0iOiJQT1NUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vbWNwIiwiYXRoIjoiU1dQQ" +
                "3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.SOUYgv1o6Ujww5Hd6aJBYywRiRAzt5NYUNoGiRH8k8n2" +
                "m1I5-pAhnIdl_PeFB5yKnKym1_UsSHaCH6irOD0K1A\",\"result\":\"ok\"},{\"name\":\"@modelcontextprotocol/cl" +
                "ient 2.6.0 ES256\",\"by\":\"@modelcontextprotocol/client 2.6.0 ES256\",\"now\":1797918984,\"method\"" +
                ":\"POST\",\"url\":\"https://api.example.com/mcp\",\"token\":\"at-1.example.token\",\"jkt\":\"MWL0J8R" +
                "lOxFRf7bzIAxFyvCtPSMaIjrry_yEGs3E2vU\",\"proof\":\"eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrI" +
                "jp7Imt0eSI6IkVDIiwieCI6IjJDUExIM2NVanZKd0ttbFRjc2YyZ2tqcS1WcXo5VkRpZlJkM2ZxYjhhR2siLCJ5IjoiY05Ta1NLb" +
                "GdMRHJkWno4eFo5T2RkVmFlRWlLV3NYQ0Z1NHdMRjRRajQ1ZyIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJrRTVUX1ZlUVg2Q1c4" +
                "RVA5b3hPcjhBIiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4" +
                "NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.g8uILIDnr_hVnGwsHSW5aeYNrK3" +
                "bSKbucy2hyUk_q20HvBn6K0i23qU6cjYHw8mMyALDznv10ncFzxaMpsUH7Q\",\"result\":\"ok\"},{\"name\":\"@modelc" +
                "ontextprotocol/client 2.6.0 EdDSA\",\"by\":\"@modelcontextprotocol/client 2.6.0 EdDSA\",\"now\":1797" +
                "918984,\"method\":\"POST\",\"url\":\"https://api.example.com/mcp\",\"token\":\"at-1.example.token\"," +
                "\"jkt\":\"KlX80rnSzkUUA_d-3Zs4Zwerz4dt1PMl2lkZ5YiQ1cI\",\"proof\":\"eyJhbGciOiJFZERTQSIsInR5cCI6ImRw" +
                "b3Arand0IiwiandrIjp7Imt0eSI6Ik9LUCIsImNydiI6IkVkMjU1MTkiLCJ4IjoicnBGcHllQ3QybFpHQUZyOEdLYWJKLUNBVmZp" +
                "UEpMajNOdjd0OFhDNXZGcyJ9fQ.eyJqdGkiOiJkTmtJVTBrLTNFTEgzSHFyWUMtTVp3IiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0d" +
                "HBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6d" +
                "WVPQVB2T0RVeHBja2hsX2tsMCJ9.0feNVp-ltyzK5gijfgN9OoUCQd3Gnkz_2ksUP78g0XCm8HrB3Uxa8r4GkiTMzESz0xLkJA89" +
                "3i7OTJLupPEyDQ\",\"result\":\"ok\"}]"

        const val DPOP_TARGETS =
            "[{\"address\":\"https://api.example.com\",\"htu\":\"https://api.example.com/\"},{\"address\":\"HTTPS" +
                "://API.Example.com:443/a?b=1#c\",\"htu\":\"https://api.example.com/a\"},{\"address\":\"http://localh" +
                "ost:80/a\",\"htu\":\"http://localhost/a\"},{\"address\":\"http://localhost:8080/a/\",\"htu\":\"http:" +
                "//localhost:8080/a/\"},{\"address\":\"https://api.example.com/a%2Fb/%7e%20x\",\"htu\":\"https://api." +
                "example.com/a%2Fb/~%20x\"}]"

        const val PROOF_CLAIMS =
            "{\"ath\":\"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0\"," +
                "\"htm\":\"GET\",\"htu\":\"https://api.example.com/orders\",\"iat\":1700000000,\"jti\":\"id-1\"}"

        const val AT = 1_700_000_000L

        const val ORDERS_URL = "https://api.example.com/orders"
    }

    private class ZitadelFixedClock(epochSecond: Long) : ZitadelClock {
        private var current: Instant = Instant.ofEpochSecond(epochSecond)

        override fun now(): Instant = current

        fun advance(by: Duration) {
            current = current.plus(by)
        }
    }

    private object TestKeys {
        fun ed25519(): KeyPair = KeyPairGenerator.getInstance("Ed25519").generateKeyPair()

        fun pem(): String {
            val generator = KeyPairGenerator.getInstance("EC")
            generator.initialize(ECGenParameterSpec("secp256r1"))
            return "-----BEGIN PRIVATE KEY-----\n" +
                Base64.getMimeEncoder()
                    .encodeToString(generator.generateKeyPair().getPrivate().encoded) +
                "\n-----END PRIVATE KEY-----\n"
        }

        fun signer(): ZitadelPemSigner = ZitadelPemSigner(pem(), "ES256", null)

        fun base64(bytes: ByteArray): String =
            Base64.getUrlEncoder().withoutPadding().encodeToString(bytes)

        fun base64(text: String): String = base64(text.toByteArray(Charsets.UTF_8))

        fun random(length: Int): ByteArray {
            val bytes = ByteArray(length)
            SecureRandom().nextBytes(bytes)
            return bytes
        }

        fun sign(key: PrivateKey, algorithm: String, header: String, claims: String): String {
            val input = base64(header) + "." + base64(claims)
            val signature = Signature.getInstance(algorithm)
            signature.initSign(key)
            signature.update(input.toByteArray(Charsets.US_ASCII))
            return input + "." + base64(signature.sign())
        }

        fun hmac(secret: ByteArray, header: String, claims: String): String {
            val input = base64(header) + "." + base64(claims)
            return input +
                "." +
                base64(Bytes.hmacSha256(secret, input.toByteArray(Charsets.US_ASCII)))
        }
    }

    private val clock = ZitadelFixedClock(AT)

    private fun text(value: Any?): String = requireNotNull(Json.text(value))

    private fun numberOf(value: Any?): Long = requireNotNull(value as? Number).toLong()

    private fun generated(vector: Map<String, Any?>): MutableMap<String, Any?> {
        val c = LinkedHashMap(vector)
        if ("a jwk with the private key" == c["name"]) {
            val pair = TestKeys.ed25519()
            val open = pair.getPublic().encoded
            val secret = pair.getPrivate().encoded
            val x = TestKeys.base64(open.copyOfRange(open.size - 32, open.size))
            val d = TestKeys.base64(secret.copyOfRange(secret.size - 32, secret.size))
            val jwk = mapOf<String, Any?>("kty" to "OKP", "crv" to "Ed25519", "x" to x)
            c["jkt"] = ZitadelThumbprint.of(ZitadelPublicKey(jwk, "EdDSA", null))
            c["proof"] =
                TestKeys.sign(
                    pair.getPrivate(),
                    "Ed25519",
                    "{\"alg\":\"EdDSA\",\"jwk\":{\"kty\":\"OKP\",\"crv\":\"Ed25519\",\"x\":\"" +
                        x +
                        "\",\"d\":\"" +
                        d +
                        "\"},\"typ\":\"dpop+jwt\"}",
                    PROOF_CLAIMS,
                )
        }
        if ("alg HS256" == c["name"]) {
            val secret = TestKeys.random(32)
            c["proof"] =
                TestKeys.hmac(
                    secret,
                    "{\"alg\":\"HS256\",\"typ\":\"dpop+jwt\",\"jwk\":{\"kty\":\"oct\",\"k\":\"" +
                        TestKeys.base64(secret) +
                        "\"}}",
                    PROOF_CLAIMS,
                )
        }
        return c
    }

    private fun senderAt(at: Long): ZitadelDPoPSender =
        ZitadelDPoPSender(ZitadelPemSigner(TestKeys.pem(), "ES256", null), ZitadelFixedClock(at))

    private fun checker(nonce: ZitadelSealer?): ZitadelDPoPChecker =
        ZitadelDPoPChecker(
            ZitadelReplayGuard(ZitadelMemoryCache(100, clock)),
            null,
            null,
            nonce,
            false,
            clock,
        )

    private fun boundTo(sender: ZitadelDPoPSender): ZitadelClaims =
        ZitadelClaims(mapOf("cnf" to mapOf("jkt" to sender.thumbprint())))

    private fun bound(sender: ZitadelDPoPSender, nonce: String?): ZitadelHttpRequest =
        sender.prove(ZitadelHttpRequest.get(ORDERS_URL), ZitadelAccessToken.of("at"), nonce)

    private fun name(work: () -> Unit): String? =
        try {
            work()
            "ok"
        } catch (e: ZitadelAuthException) {
            e.serverError()
        }

    private fun header(headers: Map<String, String>): String? =
        headers.entries.firstOrNull { it.key.equals("dpop-nonce", ignoreCase = true) }?.value

    private fun replaceHeader(
        good: ZitadelHttpRequest,
        name: String,
        values: List<String>?,
    ): ZitadelHttpRequest {
        val headers = good.headers.filterKeys { !it.equals(name, ignoreCase = true) }.toMutableMap()
        if (values != null) {
            headers[name] = values
        }
        return ZitadelHttpRequest("GET", good.url, headers, good.body)
    }

    private fun issued(issuer: String, claims: ZitadelClaims): ZitadelClaims {
        val all = LinkedHashMap<String, Any?>()
        for (name in listOf("cnf", "sub", "client_id")) {
            val value = claims.get(name)
            if (value != null) {
                all[name] = value
            }
        }
        all["iss"] = issuer
        return ZitadelClaims(all)
    }

    private fun verifyChecker(
        checker: ZitadelProofChecker,
        claims: ZitadelClaims,
        proven: () -> ZitadelHttpRequest,
    ) {
        checker.check(proven(), claims)
        assertFailsWith<ZitadelAuthException> {
            checker.check(ZitadelHttpRequest.get("https://api.example.com/"), claims)
        }
    }

    private fun verifySender(sender: ZitadelProofSender) {
        val request =
            ZitadelHttpRequest.of("POST", "https://api.example.com/orders?page=1")
                .withBody("{\"a\":1}")
        val out = sender.prove(request, ZitadelAccessToken.of("access"), "nonce")
        assertTrue(out.method == "POST" && out.url == request.url, "the request is changed")
        assertTrue(out.headers != request.headers, "no proof is added")
        assertEquals(request.text(), out.text(), "the body is lost")
    }

    private fun rsa(): String {
        val generator = KeyPairGenerator.getInstance("RSA")
        generator.initialize(2048)
        return "-----BEGIN PRIVATE KEY-----\n" +
            Base64.getMimeEncoder()
                .encodeToString(generator.generateKeyPair().getPrivate().encoded) +
            "\n-----END PRIVATE KEY-----\n"
    }

    @Test
    fun dPoPCases() {
        for (one in Json.list(Json.parse(DPOP_CASES))) {
            val c = generated(Json.map(one))
            val at = ZitadelFixedClock(numberOf(c["now"]))
            val checker =
                ZitadelDPoPChecker(
                    ZitadelReplayGuard(ZitadelMemoryCache(100, at)),
                    null,
                    null,
                    null,
                    false,
                    at,
                )
            var request =
                ZitadelHttpRequest.of(text(c["method"]), text(c["url"]))
                    .withHeader("authorization", "DPoP " + c["token"])
            if (c["proof"] != null) {
                request = request.withHeader("dpop", text(c["proof"]))
            }
            val values: Map<String, Any?> =
                if (c["jkt"] == null) emptyMap() else mapOf("cnf" to mapOf("jkt" to c["jkt"]))
            val claims = ZitadelClaims(values)
            val sent = request
            if (c["result"] == "ok") {
                checker.check(sent, claims)
            } else {
                assertFailsWith<ZitadelAuthException>(text(c["name"])) {
                    checker.check(sent, claims)
                }
            }
        }
    }

    @Test
    fun dPoPTargets() {
        for (one in Json.list(Json.parse(DPOP_TARGETS))) {
            val c = Json.map(one)
            assertEquals(c["htu"], Targets.canonical(URI.create(text(c["address"]))))
        }
    }

    @Test
    fun escapesThePathAsTheOtherLibrariesDo() {
        val cases =
            mapOf(
                "https://a.example/\u00e9" to "https://a.example/%C3%A9",
                "https://a.example/x/../orders" to "https://a.example/orders",
                "https://a.example/a/./b/%2E%2e" to "https://a.example/a/",
                "https://My_svc:8443/a" to "https://my_svc:8443/a",
            )
        for ((address, expected) in cases) {
            assertEquals(expected, Targets.canonical(URI.create(address)), address)
        }
    }

    @Test
    fun acceptsAProofForAHostWithAnUnderscore() {
        val sender = senderAt(AT)
        val request =
            sender.prove(
                ZitadelHttpRequest.get("https://my_svc/orders"),
                ZitadelAccessToken.of("at"),
                null,
            )
        checker(null).check(request, boundTo(sender))
    }

    @Test
    fun dPoPSender() {
        val sender = senderAt(AT)
        assertEquals("ES256", sender.algorithm())
        val input = ZitadelHttpRequest.of("POST", "https://API.example.com:443/orders?page=1")
        val out = sender.prove(input, ZitadelAccessToken.of("token"), "n-1")
        assertNull(input.header("dpop"))
        assertEquals("DPoP token", out.header("authorization"))
        val parts = requireNotNull(out.header("dpop")).split(".")
        val decoder = Base64.getUrlDecoder()
        val header = Json.`object`(String(decoder.decode(parts[0]), Charsets.UTF_8))
        val claims = Json.`object`(String(decoder.decode(parts[1]), Charsets.UTF_8))
        assertEquals("dpop+jwt", header["typ"])
        assertNull(Json.map(header["jwk"])["d"])
        assertEquals("POST", claims["htm"])
        assertEquals("https://api.example.com/orders", claims["htu"])
        assertEquals(Bytes.sha256Url("token"), claims["ath"])
        assertEquals("n-1", claims["nonce"])
        val again = sender.prove(input, null, null)
        val next =
            Json.`object`(
                String(
                    decoder.decode(requireNotNull(again.header("dpop")).split(".")[1]),
                    Charsets.UTF_8,
                ),
            )
        assertNull(again.header("authorization"))
        assertNull(next["ath"])
        assertNull(next["nonce"])
        assertNotEquals(claims["jti"], next["jti"])
        verifySender(sender)
    }

    @Test
    fun dPoPCheckerContract() {
        val sender = senderAt(AT)
        verifyChecker(checker(null), boundTo(sender)) { bound(sender, null) }
    }

    @Test
    fun aProofWorksOnce() {
        val ahead = senderAt(AT + 300)
        val claims = boundTo(ahead)
        val checker = checker(null)
        val request = bound(ahead, null)
        val wrong = ZitadelHttpRequest("PUT", request.url, request.headers, request.body)
        assertFailsWith<ZitadelAuthException> { checker.check(wrong, claims) }
        checker.check(request, claims)
        for (later in listOf(0L, 600L)) {
            clock.advance(Duration.ofSeconds(later))
            val error = assertFailsWith<ZitadelAuthException> { checker.check(request, claims) }
            assertEquals(ZitadelErrorCode.PROOF_REPEATED, error.code())
            assertEquals("invalid_dpop_proof", error.serverError())
        }
        val broken =
            object : ZitadelCache {
                override fun get(key: String): String? = null

                override fun put(key: String, value: String, lifeSeconds: Long) {}

                override fun addIfAbsent(key: String, lifeSeconds: Long): Boolean =
                    throw IllegalStateException("down")

                override fun addWithinLimit(
                    key: String,
                    lifeSeconds: Long,
                    quota: ZitadelQuota,
                ): ZitadelAddOutcome = throw IllegalStateException("down")
            }
        val down =
            ZitadelDPoPChecker(
                ZitadelReplayGuard(broken),
                null,
                null,
                null,
                false,
                ZitadelFixedClock(AT + 300),
            )
        val error = assertFailsWith<ZitadelAuthException> { down.check(bound(ahead, null), claims) }
        assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE, error.code())
    }

    @Nested
    inner class AUserHoldsALimitedNumberOfProofs {
        private val sender = senderAt(AT)

        private fun limited(limit: Int?, at: ZitadelFixedClock): ZitadelDPoPChecker =
            ZitadelDPoPChecker(
                ZitadelReplayGuard(ZitadelMemoryCache(100, at)),
                null,
                null,
                null,
                false,
                at,
                limit,
            )

        private fun claims(sub: String, client: String): ZitadelClaims =
            ZitadelClaims(
                mapOf(
                    "cnf" to mapOf("jkt" to sender.thumbprint()),
                    "sub" to sub,
                    "client_id" to client,
                ),
            )

        @Test
        fun refusesTheNextProofOfThatUserAndClientOnly() {
            val one = limited(1, clock)
            val alice = claims("alice", "web")
            val used = bound(sender, null)
            one.check(used, alice)
            val error =
                assertFailsWith<ZitadelAuthException> { one.check(bound(sender, null), alice) }
            assertEquals(ZitadelErrorCode.PROOF_LIMIT_REACHED, error.code())
            assertEquals(429, error.code().httpStatus())
            val again = assertFailsWith<ZitadelAuthException> { one.check(used, alice) }
            assertEquals(ZitadelErrorCode.PROOF_REPEATED, again.code())
            one.check(bound(sender, null), claims("bob", "web"))
            one.check(bound(sender, null), claims("alice", "cli"))
        }

        @Test
        fun keepsASeparateLimitForEachIssuer() {
            val one = limited(1, clock)
            for (user in listOf(claims("alice", "web"), boundTo(sender))) {
                val first = issued("https://a.example", user)
                one.check(bound(sender, null), first)
                val error =
                    assertFailsWith<ZitadelAuthException> { one.check(bound(sender, null), first) }
                assertEquals(ZitadelErrorCode.PROOF_LIMIT_REACHED, error.code())
                one.check(bound(sender, null), issued("https://b.example", user))
            }
        }

        @Test
        fun storesOnlyTheHashOfTheOwner() {
            val owners = ArrayList<String>()
            val cache =
                object : ZitadelCache {
                    override fun get(key: String): String? = null

                    override fun put(key: String, value: String, lifeSeconds: Long) {}

                    override fun addIfAbsent(key: String, lifeSeconds: Long): Boolean = true

                    override fun addWithinLimit(
                        key: String,
                        lifeSeconds: Long,
                        quota: ZitadelQuota,
                    ): ZitadelAddOutcome {
                        owners.add(quota.owner)
                        return ZitadelAddOutcome.ADDED
                    }
                }
            val one =
                ZitadelDPoPChecker(ZitadelReplayGuard(cache), null, null, null, false, clock, 1)
            one.check(
                bound(sender, null),
                issued("https://a.example/<é>&\"", claims("<a>&/é\u2028\b\u0001\"\\", "")),
            )
            val raw =
                "[\"sub\",\"https://a.example/<é>&\\\"\",\"<a>&/é\u2028\\b\\u0001\\\"\\\\\",\"\"]"
            val sum = MessageDigest.getInstance("SHA-256").digest(raw.toByteArray(Charsets.UTF_8))
            assertEquals(
                listOf(
                    "zitadel:replay:owner:" +
                        Base64.getUrlEncoder().withoutPadding().encodeToString(sum),
                ),
                owners,
            )
        }

        @Test
        fun countsTokensWithoutASubjectAgainstTheirKey() {
            val one = limited(1, clock)
            one.check(bound(sender, null), boundTo(sender))
            val error =
                assertFailsWith<ZitadelAuthException> {
                    one.check(bound(sender, null), boundTo(sender))
                }
            assertEquals(ZitadelErrorCode.PROOF_LIMIT_REACHED, error.code())
            one.check(bound(sender, null), claims("alice", "web"))
        }

        @Test
        fun doesNotCountARefusedProof() {
            val one = limited(1, clock)
            val alice = claims("alice", "web")
            val request = bound(sender, null)
            val wrong = ZitadelHttpRequest("PUT", request.url, request.headers, request.body)
            assertFailsWith<ZitadelAuthException> { one.check(wrong, alice) }
            one.check(bound(sender, null), alice)
        }

        @Test
        fun freesRoomWhenAProofExpires() {
            val one = limited(1, clock)
            val later = ZitadelDPoPSender(TestKeys.signer(), clock)
            val owner =
                ZitadelClaims(
                    mapOf(
                        "cnf" to mapOf("jkt" to later.thumbprint()),
                        "sub" to "alice",
                        "client_id" to "web",
                    ),
                )
            one.check(bound(later, null), owner)
            clock.advance(Duration.ofSeconds(301))
            one.check(bound(later, null), owner)
        }

        @Test
        fun holds5000ProofsByDefault() {
            assertEquals(5000, checker(null).maxProofsPerUser())
            assertEquals(7, limited(7, clock).maxProofsPerUser())
        }
    }

    @Test
    fun dPoPNonce() {
        val checker = checker(ZitadelSealer(listOf(ZitadelSecret.of("0123456789abcdef".repeat(2)))))
        val sender = ZitadelDPoPSender(ZitadelPemSigner(TestKeys.pem(), "ES256", null), clock)
        val claims = boundTo(sender)
        val fresh =
            assertFailsWith<ZitadelProofRefusedException> {
                checker.check(bound(sender, null), claims)
            }
        assertEquals("use_dpop_nonce", fresh.serverError())
        val nonce = requireNotNull(header(fresh.headers()))
        assertNull(header(checker.check(bound(sender, nonce), claims)))
        assertEquals("use_dpop_nonce", name { checker.check(bound(sender, "forged"), claims) })
        clock.advance(Duration.ofMinutes(3))
        assertNotNull(header(checker.check(bound(sender, nonce), claims)), "an old nonce")
        clock.advance(Duration.ofMinutes(3))
        val expired =
            assertFailsWith<ZitadelProofRefusedException> {
                checker.check(bound(sender, nonce), claims)
            }
        assertEquals("use_dpop_nonce", expired.serverError())
        assertNotNull(header(expired.headers()))
    }

    @Test
    fun aProofNeedsOneTokenOfTheDPoPScheme() {
        val sender = senderAt(AT)
        val claims = boundTo(sender)
        val good = bound(sender, null)
        val proof = requireNotNull(good.header("dpop"))
        val changes =
            listOf(
                replaceHeader(good, "dpop", listOf(proof, proof)),
                replaceHeader(good, "authorization", listOf("Bearer at")),
                replaceHeader(good, "authorization", null),
                replaceHeader(good, "authorization", listOf("DPoP at", "DPoP at")),
                good.withUrl(URI.create("/orders")),
            )
        for (changed in changes) {
            assertFailsWith<ZitadelAuthException> { checker(null).check(changed, claims) }
        }
        assertFailsWith<ZitadelAuthException> {
            checker(null).check(good, ZitadelClaims(mapOf("cnf" to "x")))
        }
    }

    @Test
    fun dPoPConfiguration() {
        val replay = ZitadelReplayGuard(ZitadelMemoryCache(1, clock))
        for (window in listOf(360L, 0L)) {
            assertFailsWith<ZitadelAuthException> {
                ZitadelDPoPChecker(replay, null, window, null, false, clock)
            }
        }
        for (algorithms in listOf(listOf("none"), listOf("HS256"), emptyList<String>())) {
            assertFailsWith<ZitadelAuthException> {
                ZitadelDPoPChecker(replay, algorithms, null, null, false, clock)
            }
        }
        for (limit in listOf(0, -1)) {
            val error =
                assertFailsWith<ZitadelAuthException> {
                    ZitadelDPoPChecker(replay, null, null, null, false, clock, limit)
                }
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code())
            assertEquals("maxProofsPerUser", error.field())
        }
        assertFailsWith<ZitadelAuthException> { ZitadelDPoPChecker(null) }
        val checker = ZitadelDPoPChecker(replay, listOf("EdDSA"), null, null, true, clock)
        assertTrue(checker.allowBearer())
        assertTrue(checker.bindsKey())
        assertEquals(1, checker.algorithms().size)
        val sender = senderAt(AT)
        assertFailsWith<ZitadelAuthException> {
            checker.check(bound(sender, null), boundTo(sender))
        }
        assertFailsWith<ZitadelAuthException> { ZitadelDPoPSender(null) }
        assertFailsWith<ZitadelAuthException> { ZitadelDPoPSender(ZitadelPemSigner(rsa())) }
    }
}
