package com.zitadel.auth.proof;

import org.junit.jupiter.api.Nested;
import com.zitadel.auth.port.ZitadelQuota;
import com.zitadel.auth.port.ZitadelAddOutcome;
import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.TestKeys;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelPemSigner;
import com.zitadel.auth.port.ZitadelCache;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.testkit.ZitadelProofCheckerContract;
import com.zitadel.auth.testkit.ZitadelProofSenderContract;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.jose.ZitadelThumbprint;
import java.net.URI;
import com.zitadel.auth.failure.ZitadelChallenge;
import com.zitadel.auth.resource.ZitadelSentToken;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

class DpopTest {
    private static final String DPOP_CASES =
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
            "3i7OTJLupPEyDQ\",\"result\":\"ok\"}]";

    private static final String DPOP_TARGETS =
            "[{\"address\":\"https://api.example.com\",\"htu\":\"https://api.example.com/\"},{\"address\":\"HTTPS" +
            "://API.Example.com:443/a?b=1#c\",\"htu\":\"https://api.example.com/a\"},{\"address\":\"http://localh" +
            "ost:80/a\",\"htu\":\"http://localhost/a\"},{\"address\":\"http://localhost:8080/a/\",\"htu\":\"http:" +
            "//localhost:8080/a/\"},{\"address\":\"https://api.example.com/a%2Fb/%7e%20x\",\"htu\":\"https://api." +
            "example.com/a%2Fb/~%20x\"}]";

    @Test
    void dPoPCases() {
        for (var one : Json.list(Json.parse(DPOP_CASES))) {
            Map<String, Object> c = generated(Json.map(one));
            var clock = new ZitadelFixedClock(((Number) c.get("now")).longValue());
            var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache(100, clock)), null,
                    null, null, false, clock);
            var request = ZitadelHttpRequest.of(Json.text(c.get("method")), Json.text(c.get("url")))
                    .withHeader("authorization", "DPoP " + c.get("token"));
            if (c.get("proof") != null) {
                request = request.withHeader("dpop", Json.text(c.get("proof")));
            }
            var claims = new ZitadelClaims(c.get("jkt") == null ? Map.of()
                    : Map.of("cnf", Map.of("jkt", c.get("jkt"))));
            var sent = request;
            if ("ok".equals(c.get("result"))) {
                assertDoesNotThrow(() -> checker.check(sent, claims), Json.text(c.get("name")));
            } else {
                assertThrows(ZitadelAuthException.class, () -> checker.check(sent, claims),
                        Json.text(c.get("name")));
            }
        }
    }

    private static final String PROOF_CLAIMS = "{\"ath\":\"SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0\","
            + "\"htm\":\"GET\",\"htu\":\"https://api.example.com/orders\",\"iat\":1700000000,\"jti\":\"id-1\"}";

    private static Map<String, Object> generated(Map<String, Object> vector) {
        var c = new LinkedHashMap<>(vector);
        if ("a jwk with the private key".equals(c.get("name"))) {
            var pair = TestKeys.ed25519();
            var open = pair.getPublic().getEncoded();
            var secret = pair.getPrivate().getEncoded();
            var x = TestKeys.base64(Arrays.copyOfRange(open, open.length - 32, open.length));
            var d = TestKeys.base64(Arrays.copyOfRange(secret, secret.length - 32, secret.length));
            var jwk = Map.<String, Object>of("kty", "OKP", "crv", "Ed25519", "x", x);
            c.put("jkt", ZitadelThumbprint.of(new ZitadelPublicKey(jwk, "EdDSA", null)));
            c.put("proof", TestKeys.sign(pair.getPrivate(), "Ed25519",
                    "{\"alg\":\"EdDSA\",\"jwk\":{\"kty\":\"OKP\",\"crv\":\"Ed25519\",\"x\":\"" + x + "\",\"d\":\""
                            + d + "\"},\"typ\":\"dpop+jwt\"}",
                    PROOF_CLAIMS));
        }
        if ("alg HS256".equals(c.get("name"))) {
            var secret = TestKeys.random(32);
            c.put("proof", TestKeys.hmac(secret,
                    "{\"alg\":\"HS256\",\"typ\":\"dpop+jwt\",\"jwk\":{\"kty\":\"oct\",\"k\":\""
                            + TestKeys.base64(secret) + "\"}}",
                    PROOF_CLAIMS));
        }
        return c;
    }

    @Test
    void dPoPTargets() {
        for (var one : Json.list(Json.parse(DPOP_TARGETS))) {
            Map<String, Object> c = Json.map(one);
            assertEquals(c.get("htu"), Targets.canonical(URI.create(Json.text(c.get("address")))));
        }
    }

    @Test
    void escapesThePathAsTheOtherLibrariesDo() {
        for (var one : Map.of("https://a.example/\u00e9", "https://a.example/%C3%A9",
                "https://a.example/x/../orders", "https://a.example/orders",
                "https://a.example/a/./b/%2E%2e", "https://a.example/a/",
                "https://My_svc:8443/a", "https://my_svc:8443/a").entrySet()) {
            assertEquals(one.getValue(), Targets.canonical(URI.create(one.getKey())), one.getKey());
        }
    }

    @Test
    void acceptsAProofForAHostWithAnUnderscore() {
        var sender = sender(AT);
        var request = sender.prove(ZitadelHttpRequest.get("https://my_svc/orders"), ZitadelAccessToken.of("at"), null);
        assertDoesNotThrow(() -> checker(null).check(request, boundTo(sender)));
    }

    private static final long AT = 1_700_000_000L;
    private final ZitadelFixedClock clock = new ZitadelFixedClock(AT);

    private static ZitadelDPoPSender sender(long at) {
        var signer = new ZitadelPemSigner(TestKeys.pem(), "ES256", null);
        return new ZitadelDPoPSender(signer, new ZitadelFixedClock(at));
    }

    private ZitadelDPoPChecker checker(ZitadelSealer nonce) {
        return new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache(100, clock)), null, null, nonce,
                false, clock);
    }

    private static ZitadelClaims boundTo(ZitadelDPoPSender sender) {
        return new ZitadelClaims(Map.of("cnf", Map.of("jkt", sender.thumbprint())));
    }

    private static ZitadelHttpRequest bound(ZitadelDPoPSender sender, String nonce) {
        return sender.prove(ZitadelHttpRequest.get("https://api.example.com/orders"), ZitadelAccessToken.of("at"),
                nonce);
    }

    private static String name(Runnable check) {
        try {
            check.run();
            return "ok";
        } catch (ZitadelAuthException e) {
            return e.serverError();
        }
    }

    @Test
    void namesItsKeyAndAlgorithm() throws java.security.GeneralSecurityException {
        var pair = TestKeys.ed25519();
        var sender = new ZitadelDPoPSender(new ZitadelPemSigner(TestKeys.pem(pair), "EdDSA", null), clock);
        var encoded = pair.getPublic().getEncoded();
        var x = java.util.Base64.getUrlEncoder().withoutPadding()
                .encodeToString(Arrays.copyOfRange(encoded, encoded.length - 32, encoded.length));
        var canonical = "{\"crv\":\"Ed25519\",\"kty\":\"OKP\",\"x\":\"" + x + "\"}";
        var thumbprint = java.util.Base64.getUrlEncoder().withoutPadding().encodeToString(
                java.security.MessageDigest.getInstance("SHA-256")
                        .digest(canonical.getBytes(java.nio.charset.StandardCharsets.UTF_8)));
        assertEquals(thumbprint, sender.thumbprint());
        assertEquals("EdDSA", sender.algorithm());
    }

    @Test
    void readsTheTokenOfARequest() {
        Object[][] cases = {
            {"Bearer a", "bearer", "a", false},
            {"dpop a", "dpop", "a", false},
            {"DPoP  a", "dpop", "a", false},
            {"Basic a", "", null, false},
            {"DPoP", "dpop", null, true},
            {"DPoP a, b", "dpop", null, true},
            {"Basic a, Bearer b", "bearer", null, true},
        };
        for (var c : cases) {
            var request = ZitadelHttpRequest.get("https://a.example/").withHeader("authorization", (String) c[0]);
            var sent = ZitadelSentToken.read(request);
            assertEquals(c[1], sent.scheme(), (String) c[0]);
            assertEquals(c[2], sent.token(), (String) c[0]);
            assertEquals(c[3], sent.invalid(), (String) c[0]);
        }
    }

    @Test
    void offersBearerOnlyWithoutADPoPChecker() {
        var base = ZitadelChallenge.builder().scheme("Bearer").error("invalid_token").build();
        assertEquals(List.of(base), ZitadelBinding.challenges(base, "dpop", List.of()));
    }

    @Test
    void dPoPSender() {
        var sender = sender(AT);
        assertEquals("ES256", sender.algorithm());
        var in = ZitadelHttpRequest.of("POST", "https://API.example.com:443/orders?page=1");
        var out = sender.prove(in, ZitadelAccessToken.of("token"), "n-1");
        assertNull(in.header("dpop"));
        assertEquals("DPoP token", out.header("authorization"));
        var parts = out.header("dpop").split("\\.");
        var decoder = java.util.Base64.getUrlDecoder();
        var header = Json.object(new String(decoder.decode(parts[0])));
        var claims = Json.object(new String(decoder.decode(parts[1])));
        assertEquals("dpop+jwt", header.get("typ"));
        assertNull(Json.map(header.get("jwk")).get("d"));
        assertEquals("POST", claims.get("htm"));
        assertEquals("https://api.example.com/orders", claims.get("htu"));
        assertEquals(com.zitadel.auth.internal.Bytes.sha256Url("token"), claims.get("ath"));
        assertEquals("n-1", claims.get("nonce"));
        var again = sender.prove(in, null, null);
        var next = Json.object(new String(decoder.decode(again.header("dpop").split("\\.")[1])));
        assertNull(again.header("authorization"));
        assertNull(next.get("ath"));
        assertNull(next.get("nonce"));
        assertNotEquals(claims.get("jti"), next.get("jti"));
        ZitadelProofSenderContract.verify(sender);
    }

    @Test
    void dPoPCheckerContract() {
        var sender = sender(AT);
        ZitadelProofCheckerContract.verify(checker(null), boundTo(sender), () -> bound(sender, null));
    }

    @Test
    void aProofWorksOnce() {
        var ahead = sender(AT + 300);
        var claims = boundTo(ahead);
        var checker = checker(null);
        var request = bound(ahead, null);
        var wrong = new ZitadelHttpRequest("PUT", request.url(), request.headers(), request.body());
        assertThrows(ZitadelAuthException.class, () -> checker.check(wrong, claims));
        checker.check(request, claims);
        for (var later : new long[] {0, 600}) {
            clock.advance(java.time.Duration.ofSeconds(later));
            var error = assertThrows(ZitadelAuthException.class, () -> checker.check(request, claims));
            assertEquals(ZitadelErrorCode.PROOF_REPEATED, error.code());
            assertEquals("invalid_dpop_proof", error.serverError());
        }
        ZitadelCache broken = new ZitadelCache() {
            @Override
            public String get(String key) {
                return null;
            }

            @Override
            public void put(String key, String value, long lifeSeconds) {
            }

            @Override
            public boolean addIfAbsent(String key, long lifeSeconds) {
                throw new IllegalStateException("down");
            }

            @Override
            public ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds, ZitadelQuota quota) {
                throw new IllegalStateException("down");
            }
        };
        var down = new ZitadelDPoPChecker(new ZitadelReplayGuard(broken), null, null, null, false,
                new ZitadelFixedClock(AT + 300));
        var error = assertThrows(ZitadelAuthException.class, () -> down.check(bound(ahead, null), claims));
        assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE, error.code());
    }

    @Nested
    class AUserHoldsALimitedNumberOfProofs {
        private final ZitadelDPoPSender sender = sender(AT);

        private ZitadelDPoPChecker limited(Integer limit, ZitadelFixedClock at) {
            return new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache(100, at)), null, null, null,
                    false, at, limit);
        }

        private ZitadelClaims claims(String sub, String client) {
            return new ZitadelClaims(Map.of("cnf", Map.of("jkt", sender.thumbprint()), "sub", sub, "client_id",
                    client));
        }

        @Test
        void refusesTheNextProofOfThatUserAndClientOnly() {
            var one = limited(1, clock);
            var alice = claims("alice", "web");
            var used = bound(sender, null);
            one.check(used, alice);
            var error = assertThrows(ZitadelAuthException.class, () -> one.check(bound(sender, null), alice));
            assertEquals(ZitadelErrorCode.PROOF_LIMIT_REACHED, error.code());
            assertEquals(429, error.code().httpStatus());
            var again = assertThrows(ZitadelAuthException.class, () -> one.check(used, alice));
            assertEquals(ZitadelErrorCode.PROOF_REPEATED, again.code());
            one.check(bound(sender, null), claims("bob", "web"));
            one.check(bound(sender, null), claims("alice", "cli"));
        }

        private ZitadelClaims issued(String issuer, ZitadelClaims claims) {
            var all = new LinkedHashMap<String, Object>();
            for (var name : new String[] {"cnf", "sub", "client_id"}) {
                if (claims.get(name) != null) {
                    all.put(name, claims.get(name));
                }
            }
            all.put("iss", issuer);
            return new ZitadelClaims(all);
        }

        @Test
        void keepsASeparateLimitForEachIssuer() {
            var one = limited(1, clock);
            for (var user : java.util.List.of(claims("alice", "web"), boundTo(sender))) {
                var first = issued("https://a.example", user);
                one.check(bound(sender, null), first);
                var error = assertThrows(ZitadelAuthException.class, () -> one.check(bound(sender, null), first));
                assertEquals(ZitadelErrorCode.PROOF_LIMIT_REACHED, error.code());
                one.check(bound(sender, null), issued("https://b.example", user));
            }
        }

        @Test
        void storesOnlyTheHashOfTheOwner() throws java.security.GeneralSecurityException {
            var owners = new java.util.ArrayList<String>();
            var cache = new ZitadelCache() {
                @Override
                public String get(String key) {
                    return null;
                }

                @Override
                public void put(String key, String value, long lifeSeconds) {
                }

                @Override
                public boolean addIfAbsent(String key, long lifeSeconds) {
                    return true;
                }

                @Override
                public ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds, ZitadelQuota quota) {
                    owners.add(quota.owner());
                    return ZitadelAddOutcome.ADDED;
                }
            };
            var one = new ZitadelDPoPChecker(new ZitadelReplayGuard(cache), null, null, null, false, clock, 1);
            one.check(bound(sender, null), issued("https://a.example/<é>&\"",
                    claims("<a>&/é\u2028\b\001\"\\", "")));
            var raw = "[\"sub\",\"https://a.example/<é>&\\\"\",\"<a>&/é\u2028\\b\\u0001\\\"\\\\\",\"\"]";
            var sum = java.security.MessageDigest.getInstance("SHA-256")
                    .digest(raw.getBytes(java.nio.charset.StandardCharsets.UTF_8));
            assertEquals(java.util.List.of("zitadel:replay:owner:"
                    + java.util.Base64.getUrlEncoder().withoutPadding().encodeToString(sum)), owners);
        }

        @Test
        void countsTokensWithoutASubjectAgainstTheirKey() {
            var one = limited(1, clock);
            one.check(bound(sender, null), boundTo(sender));
            var error = assertThrows(ZitadelAuthException.class,
                    () -> one.check(bound(sender, null), boundTo(sender)));
            assertEquals(ZitadelErrorCode.PROOF_LIMIT_REACHED, error.code());
            one.check(bound(sender, null), claims("alice", "web"));
        }

        @Test
        void doesNotCountARefusedProof() {
            var one = limited(1, clock);
            var alice = claims("alice", "web");
            var request = bound(sender, null);
            var wrong = new ZitadelHttpRequest("PUT", request.url(), request.headers(), request.body());
            assertThrows(ZitadelAuthException.class, () -> one.check(wrong, alice));
            one.check(bound(sender, null), alice);
        }

        @Test
        void freesRoomWhenAProofExpires() {
            var one = limited(1, clock);
            var later = new ZitadelDPoPSender(TestKeys.signer(), clock);
            var bound = new ZitadelClaims(Map.of("cnf", Map.of("jkt", later.thumbprint()), "sub", "alice", "client_id",
                    "web"));
            one.check(bound(later, null), bound);
            clock.advance(java.time.Duration.ofSeconds(301));
            one.check(bound(later, null), bound);
        }

        @Test
        void holds5000ProofsByDefault() {
            assertEquals(5000, checker(null).maxProofsPerUser());
            assertEquals(7, limited(7, clock).maxProofsPerUser());
        }
    }

    @Test
    void dPoPNonce() {
        var checker = checker(new ZitadelSealer(java.util.List.of(ZitadelSecret.of("0123456789abcdef".repeat(2)))));
        var fixed = new ZitadelFixedClock(AT);
        var sender = new ZitadelDPoPSender(new ZitadelPemSigner(TestKeys.pem(), "ES256", null), clock);
        var claims = boundTo(sender);
        var fresh = assertThrows(ZitadelProofRefusedException.class,
                () -> checker.check(bound(sender, null), claims));
        assertEquals("use_dpop_nonce", fresh.serverError());
        String nonce = header(fresh.headers());
        assertNotNull(nonce);
        assertNull(header(checker.check(bound(sender, nonce), claims)));
        assertEquals("use_dpop_nonce", name(() -> checker.check(bound(sender, "forged"), claims)));
        clock.advance(java.time.Duration.ofMinutes(3));
        assertNotNull(header(checker.check(bound(sender, nonce), claims)), "an old nonce");
        clock.advance(java.time.Duration.ofMinutes(3));
        var expired = assertThrows(ZitadelProofRefusedException.class,
                () -> checker.check(bound(sender, nonce), claims));
        assertEquals("use_dpop_nonce", expired.serverError());
        assertNotNull(header(expired.headers()));
    }

    private static String header(Map<String, String> headers) {
        return headers.entrySet().stream().filter(e -> e.getKey().equalsIgnoreCase("dpop-nonce"))
                .map(Map.Entry::getValue).findFirst().orElse(null);
    }

    @Test
    void aProofNeedsOneTokenOfTheDPoPScheme() {
        var sender = sender(AT);
        var claims = boundTo(sender);
        var good = bound(sender, null);
        java.util.function.BiFunction<String, java.util.List<String>, ZitadelHttpRequest> with = (name, values) -> {
            var headers = new java.util.LinkedHashMap<>(good.headers());
            headers.keySet().removeIf(k -> k.equalsIgnoreCase(name));
            if (values != null) {
                headers.put(name, values);
            }
            return new ZitadelHttpRequest("GET", good.url(), headers, good.body());
        };
        for (var changed : java.util.List.of(
                with.apply("dpop", java.util.List.of(good.header("dpop"), good.header("dpop"))),
                with.apply("authorization", java.util.List.of("Bearer at")),
                with.apply("authorization", null),
                with.apply("authorization", java.util.List.of("DPoP at", "DPoP at")),
                good.withUrl(URI.create("/orders")))) {
            assertThrows(ZitadelAuthException.class, () -> checker(null).check(changed, claims));
        }
        assertThrows(ZitadelAuthException.class,
                () -> checker(null).check(good, new ZitadelClaims(Map.of("cnf", "x"))));
    }

    @Test
    void dPoPConfiguration() {
        var replay = new ZitadelReplayGuard(new ZitadelMemoryCache(1, clock));
        for (var window : java.util.List.of(360L, 0L)) {
            assertThrows(ZitadelAuthException.class,
                    () -> new ZitadelDPoPChecker(replay, null, window, null, false, clock));
        }
        for (var algorithms : java.util.List.of(java.util.List.of("none"), java.util.List.of("HS256"),
                java.util.List.<String>of())) {
            assertThrows(ZitadelAuthException.class,
                    () -> new ZitadelDPoPChecker(replay, algorithms, null, null, false, clock));
        }
        for (var limit : java.util.List.of(0, -1)) {
            var error = assertThrows(ZitadelAuthException.class,
                    () -> new ZitadelDPoPChecker(replay, null, null, null, false, clock, limit));
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
            assertEquals("maxProofsPerUser", error.field());
        }
        assertThrows(ZitadelAuthException.class, () -> new ZitadelDPoPChecker(null));
        var checker = new ZitadelDPoPChecker(replay, java.util.List.of("EdDSA"), null, null, true, clock);
        assertTrue(checker.allowBearer());
        assertTrue(checker.bindsKey());
        assertEquals(1, checker.algorithms().size());
        var sender = sender(AT);
        assertThrows(ZitadelAuthException.class, () -> checker.check(bound(sender, null), boundTo(sender)));
        assertThrows(ZitadelAuthException.class, () -> new ZitadelDPoPSender(null));
        assertThrows(ZitadelAuthException.class, () -> new ZitadelDPoPSender(new ZitadelPemSigner(rsa())));
    }

    private static String rsa() {
        try {
            var generator = java.security.KeyPairGenerator.getInstance("RSA");
            generator.initialize(2048);
            return "-----BEGIN PRIVATE KEY-----\n" + java.util.Base64.getMimeEncoder()
                    .encodeToString(generator.generateKeyPair().getPrivate().getEncoded())
                    + "\n-----END PRIVATE KEY-----\n";
        } catch (java.security.GeneralSecurityException e) {
            throw new IllegalStateException(e);
        }
    }
}
