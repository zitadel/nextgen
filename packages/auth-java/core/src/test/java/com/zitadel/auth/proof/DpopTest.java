package com.zitadel.auth.proof;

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
import java.net.URI;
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
            "/api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6" +
            "fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6I" +
            "m5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQiLCJkIjoiUWpNZ2JqeGhlVXByb3BJX0F6M3MzUHlwV" +
            "TFQOVd3cjhWOEZqYUdyQzBFSSJ9LCJ0eXAiOiJkcG9wK2p3dCJ9.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9B" +
            "UHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0Ijox" +
            "NzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.NBJVS-Tljloj6d4wHlg8JZMtVe4X3F09nkmjLX1szKaTVJ2lmuxGKiTTBAIKt73m7MdL" +
            "BnrQiv6WwXMcV-H7DQ\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"a critical header\",\"now\":1700" +
            "000000,\"method\":\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.example.token" +
            "\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJFZERTQSIsImNyaXQiO" +
            "lsiZXhwIl0sImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQ" +
            "jdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUH" +
            "ZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNz" +
            "AwMDAwMDAwLCJqdGkiOiJpZC0xIn0.Dh9PZnXADTTxP_Ds08Ggxgf2s0OejqtzN1y6l8BxRB-zVgJGixbwumGu6s5egcG65kYBos" +
            "HUbYil8tskgSEVAA\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"alg none\",\"now\":1700000000,\"me" +
            "thod\":\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":" +
            "\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJub25lIiwidHlwIjoiZHBvcCtqd3Qi" +
            "LCJqd2siOnsia3R5IjoiT0tQIiwiY3J2IjoiRWQyNTUxOSIsIngiOiJuUUY0Z24zV0R3ajNzRDhnX3NrRG4yWEh4RUI3WldTaWx1" +
            "MmlERkJGdVk0In19.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0V" +
            "UIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.\"," +
            "\"result\":\"invalid_dpop_proof\"},{\"name\":\"alg HS256\",\"now\":1700000000,\"method\":\"GET\",\"u" +
            "rl\":\"https://api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3" +
            "YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"eyJhbGciOiJIUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI" +
            "6Im9jdCIsImsiOiJjMlZqY21WMCJ9fQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2ww" +
            "IiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGki" +
            "OiJpZC0xIn0.c2ln\",\"result\":\"invalid_dpop_proof\"},{\"name\":\"not a JWT\",\"now\":1700000000,\"m" +
            "ethod\":\"GET\",\"url\":\"https://api.example.com/orders\",\"token\":\"at-1.example.token\",\"jkt\":" +
            "\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proof\":\"abc\",\"result\":\"invalid_dpop_proof\"}" +
            ",{\"name\":\"too long\",\"now\":1700000000,\"method\":\"GET\",\"url\":\"https://api.example.com/orde" +
            "rs\",\"token\":\"at-1.example.token\",\"jkt\":\"DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU\",\"proo" +
            "f\":\"eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOG" +
            "dfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJ" +
            "IODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJ" +
            "zIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWF" +
            "hYSJ9.LjPIymTh9P3EN8PNsT_7IGRLqKh29Y_WFH0b2NGa1pyHHqFrv4iMNCRzE2uIhbiC5U9fKOeVJmpaCAtR9YfoAw\",\"res" +
            "ult\":\"invalid_dpop_proof\"},{\"name\":\"RFC 9449 \u00a77.1, call with a token\",\"by\":\"RFC 9449 " +
            "\u00a77.1, call with a token\",\"now\":1562262618,\"method\":\"GET\",\"url\":\"https://resource.exam" +
            "ple.org/protectedresource\",\"token\":\"Kz~8mXK1EalYznwH-LC-1fBAo.4Ljp~zsPE_NeO.gxU\",\"jkt\":\"0ZcO" +
            "CORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I\",\"proof\":\"eyJ0eXAiOiJkcG9wK2p3dCIsImFsZyI6IkVTMjU2Iiwian" +
            "drIjp7Imt0eSI6IkVDIiwieCI6Imw4dEZyaHgtMzR0VjNoUklDUkRZOXpDa0RscEJoRjQyVVFVZldWQVdCRnMiLCJ5IjoiOVZFNG" +
            "pmX09rX282NHpiVFRsY3VOSmFqSG10NnY5VERWclUwQ2R2R1JEQSIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJlMWozVl9iS2ljO" +
            "C1MQUVCIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9yZXNvdXJjZS5leGFtcGxlLm9yZy9wcm90ZWN0ZWRyZXNvdXJjZSIsI" +
            "mlhdCI6MTU2MjI2MjYxOCwiYXRoIjoiZlVIeU8ycjJaM0RaNTNFc05yV0JiMHhXWG9hTnk1OUlpS0NBcWtzbVFFbyJ9.2oW9RP35" +
            "yRqzhrtNP86L-Ey71EOptxRimPPToA1plemAgR6pxHF8y6-yqyVnmcw6Fy1dqd-jfxSYoMxhAJpLjA\",\"result\":\"ok\"}," +
            "{\"name\":\"oauth4webapi 3.8.9 ES256\",\"by\":\"oauth4webapi 3.8.9 ES256\",\"now\":1797918984,\"meth" +
            "od\":\"POST\",\"url\":\"https://api.example.com/mcp\",\"token\":\"at-1.example.token\",\"jkt\":\"YVN" +
            "DZbdRmOtjacnTBydkO41dAfJzpHR-5eVY3XNSdhI\",\"proof\":\"eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0Iiwia" +
            "ndrIjp7Imt0eSI6IkVDIiwieCI6IjhSOGZhNHRXZ3pRcUo4YUdfclZpdk5MS3hDeGtNVV9kV0YtY0J1ODhrRVEiLCJ5IjoiUksxS" +
            "i15S21yX3czN0FKZG5nY0wwUkpYS19GVFk0b0Q4WTVFek8tS2h6ayIsImNydiI6IlAtMjU2In19.eyJpYXQiOjE3OTc5MTg5ODQs" +
            "Imp0aSI6IjFMNV95bXZzNTl5dlVTbnNSTXBVNlZkSHpzQlU3S2Y5RS13TmZ4dTlVQUUiLCJodG0iOiJQT1NUIiwiaHR1IjoiaHR0" +
            "cHM6Ly9hcGkuZXhhbXBsZS5jb20vbWNwIiwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2ts" +
            "MCJ9.SOUYgv1o6Ujww5Hd6aJBYywRiRAzt5NYUNoGiRH8k8n2m1I5-pAhnIdl_PeFB5yKnKym1_UsSHaCH6irOD0K1A\",\"resu" +
            "lt\":\"ok\"},{\"name\":\"@modelcontextprotocol/client 2.6.0 ES256\",\"by\":\"@modelcontextprotocol/c" +
            "lient 2.6.0 ES256\",\"now\":1797918984,\"method\":\"POST\",\"url\":\"https://api.example.com/mcp\"," +
            "\"token\":\"at-1.example.token\",\"jkt\":\"MWL0J8RlOxFRf7bzIAxFyvCtPSMaIjrry_yEGs3E2vU\",\"proof\":" +
            "\"eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjJDUExIM2NVanZKd0ttbFRjc2" +
            "YyZ2tqcS1WcXo5VkRpZlJkM2ZxYjhhR2siLCJ5IjoiY05Ta1NLbGdMRHJkWno4eFo5T2RkVmFlRWlLV3NYQ0Z1NHdMRjRRajQ1Zy" +
            "IsImNydiI6IlAtMjU2In19.eyJqdGkiOiJrRTVUX1ZlUVg2Q1c4RVA5b3hPcjhBIiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzO" +
            "i8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQ" +
            "VB2T0RVeHBja2hsX2tsMCJ9.g8uILIDnr_hVnGwsHSW5aeYNrK3bSKbucy2hyUk_q20HvBn6K0i23qU6cjYHw8mMyALDznv10ncF" +
            "zxaMpsUH7Q\",\"result\":\"ok\"},{\"name\":\"@modelcontextprotocol/client 2.6.0 EdDSA\",\"by\":\"@mod" +
            "elcontextprotocol/client 2.6.0 EdDSA\",\"now\":1797918984,\"method\":\"POST\",\"url\":\"https://api." +
            "example.com/mcp\",\"token\":\"at-1.example.token\",\"jkt\":\"KlX80rnSzkUUA_d-3Zs4Zwerz4dt1PMl2lkZ5Yi" +
            "Q1cI\",\"proof\":\"eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Ik9LUCIsImNydiI6IkVkM" +
            "jU1MTkiLCJ4IjoicnBGcHllQ3QybFpHQUZyOEdLYWJKLUNBVmZpUEpMajNOdjd0OFhDNXZGcyJ9fQ.eyJqdGkiOiJkTmtJVTBrLT" +
            "NFTEgzSHFyWUMtTVp3IiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5Nz" +
            "kxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.0feNVp-ltyzK5gijfgN9O" +
            "oUCQd3Gnkz_2ksUP78g0XCm8HrB3Uxa8r4GkiTMzESz0xLkJA893i7OTJLupPEyDQ\",\"result\":\"ok\"}]";

    private static final String DPOP_TARGETS =
            "[{\"address\":\"https://api.example.com\",\"htu\":\"https://api.example.com/\"},{\"address\":\"HTTPS" +
            "://API.Example.com:443/a?b=1#c\",\"htu\":\"https://api.example.com/a\"},{\"address\":\"http://localh" +
            "ost:80/a\",\"htu\":\"http://localhost/a\"},{\"address\":\"http://localhost:8080/a/\",\"htu\":\"http:" +
            "//localhost:8080/a/\"},{\"address\":\"https://api.example.com/a%2Fb/%7e%20x\",\"htu\":\"https://api." +
            "example.com/a%2Fb/~%20x\"}]";

    @Test
    void dPoPCases() {
        for (var one : Json.list(Json.parse(DPOP_CASES))) {
            Map<String, Object> c = Json.map(one);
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

    @Test
    void dPoPTargets() {
        for (var one : Json.list(Json.parse(DPOP_TARGETS))) {
            Map<String, Object> c = Json.map(one);
            assertEquals(c.get("htu"), Targets.canonical(URI.create(Json.text(c.get("address")))));
        }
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
        };
        var down = new ZitadelDPoPChecker(new ZitadelReplayGuard(broken), null, null, null, false,
                new ZitadelFixedClock(AT + 300));
        var error = assertThrows(ZitadelAuthException.class, () -> down.check(bound(ahead, null), claims));
        assertEquals(ZitadelErrorCode.STORE_UNAVAILABLE, error.code());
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
