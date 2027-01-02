package com.zitadel.auth.resource;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.dialect.ZitadelExpectation;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelIssuer;
import com.zitadel.auth.identifier.ZitadelKeyId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class VerifierTest {
    private static final String JWT =
            "{\"audience\":\"https://api.example.com\",\"cases\":[{\"name\":\"RS256\",\"token\":\"eyJhbGciOiJSUzI" +
            "1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW5" +
            "0X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGx" +
            "lLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.dF_RCsb9ruJ5Aj-meCDa8dxo9uGU7VmxoHP69U3M5Oi5_OvwzT6qKX_NOnW" +
            "8c5pVeXICSvMEQsyd89gSPJwh7UL8Q6KOuYfLe8AZVoHKZPYjcjKao4raCyrIZKLD75_hwI8TNuewzxWZWIHBAafGcjjuzm7RmRc" +
            "KHuHpP9QrjLHX4YGQkNLBRrc6Xspxnsf0Uk5npnQdoOT2dAUNHmVcqgjSpImcT85W1011Ei5gxwHbfjVuo7RpeV6YwNqzerx4hvl" +
            "YFiADYfce86uBm0-_XK8I3cSR4CCCJf6AncaG8rZuQTvqrMJVfChrZc7WT_diw2GfGhHgikQMa1QvFhEpeg\",\"error\":null" +
            "},{\"name\":\"ES256\",\"token\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLTEiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQ" +
            "iOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDA" +
            "wMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.tK695EuLDt4" +
            "3C_WLGFkudOYUlmKdQKeni8w-yZ7hw2l1_sg20c24rQXixoVzfXG-uVF0ZR6uFZs3pV8v5MXLFQ\",\"error\":null},{\"nam" +
            "e\":\"v4 type JWT\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOlsi" +
            "aHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAw" +
            "MDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.MHaHi5OB-pOhWsTM" +
            "3lJ0t-soiusMvyVDYJWuMnUh_yzRf-5MtVV78DqfvGB4cvsI3CMQqXSPOycXvC0s6LUAk7Ob8DOr1H9VlXxOaTMokRFf46yje4Me" +
            "TxNRzh9oMfd0cxBnQ-TztDfjRDGxWMdelXNT1LIjJOYW8fDVmWlLUyXehjgeo_HNZ-TEXMtlnDNL9WIvUv_4KH_nnHC55kTtBKjz" +
            "Pm_xUlS_1xSC_Islhp8vQPBe_eCLIRUWPSwZbbGsObxGHufJkRSpPfuVg6GVDVj-UPad4HflxQ55jjCykVlkWXCnksWSQHQ0FeiA" +
            "hvIQrDn7oQDIGLU9Ti1pli6-Fw\",\"error\":null},{\"name\":\"expired\",\"token\":\"eyJhbGciOiJSUzI1NiIsI" +
            "mtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkI" +
            "joiYXBwIiwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTI4MDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvb" +
            "SIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.mn0vLDaWdEL8naotS4qekD9qADaJcs6KmYV57RMAmLw7BeEFp8vKOHOcgLD-aBalx" +
            "TmGsEyjiIqZsAHrUrQjo7dyVj1_y6FuvIEOIqqHHAe96N0k_lj7fhKWWMcEJdX5NQYrsEWsigqScQ-0-h4ecLGZrpro2xoVQ9m6t" +
            "fgxnsUxHS8mDvVnfKreEH58DNKcavoNOIZ3PYYaYZM5nbpRUAthw88iIGe4WXWpyBL0vmrpKFSg40-KSQqquJSfeqY3HNDJEpIqn" +
            "i_1BsBEFnA4EuZjWsG5j4PaCv3A7pwdXmFTYGnB66wFYe_6f6ZJYf93H9tf__fQgmwgS69_6HlNug\",\"error\":\"token_ex" +
            "pired\"},{\"name\":\"not yet valid\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQ" +
            "rand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjA" +
            "wLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwibmJmIjoxODA" +
            "wMDAzNjAwLCJzdWIiOiJhZGEifQ.Gc235ZhxkDAE9x2YtudtROajqx-OxV5Jl7ASWRsU2h-utEdCyBguMtl7wFuPxf4z5UauPRBh" +
            "FsaOAfu3D38YtFaAZ0njI0j61uq_PC6f5_E1a8laeYAXsnZZHdufgRVMFeBZyUDfzGKg4P07oiXKGgFcUM5fe93EISrJZ1W-IhVJ" +
            "NMEoYs-GL7vX4Bh6BClifL8Ur9_syB8pan4LqAcbkL4HgZ4LWXKpBy_W3o-NwtKmqfJtnbGRNnOrXKiX2gEnR2823ForaEzlDEOI" +
            "SgMM-G0nqWREherhglREr9rf6D2jx0DiXcxIXKZ4Y0v-p0JOWaiQE8jLDJaW8B85_u66qQ\",\"error\":\"token_invalid\"" +
            "},{\"name\":\"changed claims\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0I" +
            "n0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpY" +
            "XQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiZXZlIn0.d" +
            "F_RCsb9ruJ5Aj-meCDa8dxo9uGU7VmxoHP69U3M5Oi5_OvwzT6qKX_NOnW8c5pVeXICSvMEQsyd89gSPJwh7UL8Q6KOuYfLe8AZV" +
            "oHKZPYjcjKao4raCyrIZKLD75_hwI8TNuewzxWZWIHBAafGcjjuzm7RmRcKHuHpP9QrjLHX4YGQkNLBRrc6Xspxnsf0Uk5npnQdo" +
            "OT2dAUNHmVcqgjSpImcT85W1011Ei5gxwHbfjVuo7RpeV6YwNqzerx4hvlYFiADYfce86uBm0-_XK8I3cSR4CCCJf6AncaG8rZuQ" +
            "TvqrMJVfChrZc7WT_diw2GfGhHgikQMa1QvFhEpeg\",\"error\":\"token_invalid\"},{\"name\":\"wrong key\",\"t" +
            "oken\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXh" +
            "hbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHB" +
            "zOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.RoPTK5Fc_tjRyB3S1vJtKbqC4DYQNelZqjc" +
            "s5fCwMVmfwykXOBQw406BZmGQgHFWKeuRJGycwV3PjoiCzL5myGmuNtfHuudN-hvNRflrtHbFgHbF0hPSBj2oFZM7hwQnsQYNaWh" +
            "hKIQgvAZEQErKDXcHSydEapzp5Pa-ArnmQ_LBLezoxVVxqVI_jr22Gt666v489H9P4wpZZ_NtjbSmMmJL9t0vPLhmPArQeQTOJX4" +
            "kZ49XRgcdTxx2kRQweBzfC6FFQ7knLGzcgIw73J9JmzuKxzpS_AQD75Oh-FG0khQzA2cmBUxFnFNqD-RzvrUfXlmw5_GhwGZnieA" +
            "xo6lJdA\",\"error\":\"token_invalid\"},{\"name\":\"wrong issuer\",\"token\":\"eyJhbGciOiJSUzI1NiIsIm" +
            "tpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIj" +
            "oiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZXZpbC5leGFtcGxlLmNvbSIsIm" +
            "p0aSI6ImoxIiwic3ViIjoiYWRhIn0.dR4KE7nRf_88Rw9K_FyRr_v0Tq07kZ-hlT9F8cYcT0dvDTJUK7MIomz1YImQHsq1KiDzm7" +
            "AzOK1kq6yKDUpZrNMChxoMyF3XVarCu0t3owYzoREug94BDw_s1udPPalmXwG9MzDuuSbkyd-TS-KlYa8wP8DPOiOcvvxkqbK8hv" +
            "kh6cT-p2Qv4n0cPIl8I-U3k9NP1MrFDK4OsXHQtxfb8XEjBI3cprs1c5-4OeJKjAbv_lx49LBQibesRBCDbaogQWSNzlhr79dP17" +
            "i7KvY6s0GnEIXshpzwtd0lnBVgv3wISPSLUfsLKaBim4O0UlTGeBybj1u14DBA3SPw2Sx7Cg\",\"error\":\"token_invalid" +
            "\"},{\"name\":\"wrong audience\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand" +
            "0In0.eyJhdWQiOiJodHRwczovL290aGVyLmV4YW1wbGUuY29tIiwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJ" +
            "pYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0" +
            ".ZI4_56ZwlmiTgBdAWi778Y9uWZkRO7BOIO2sf_UE0ln_PhAOf5vpts4VnqqB8oVKPgF4wZjjEElQzW_TiOFj47VVAVMw_OAXYfR" +
            "kqXGh6pnfBWD9h3bm2X4LaR8-Fy-n8-9yN5f-RI7D73cu5Ji8X6yPO2fRnE9SEJEz7t7y6kKHfdy2IToSbjFswx9okZBE1t7z5UZ" +
            "0GHWib-7esvGUb5onENIoHkmXXBZ4raK2xgH4olzf0YiBbHMsAQLdtsYjYRbs55tmoiF7TB0YAViH7RP1oF_EnoKkhah7v9gORap" +
            "LnujIhjRHzNsqA0AmIvYmGWfxYDaKgNipud33BDBZdg\",\"error\":\"token_invalid\"},{\"name\":\"ID token\",\"" +
            "token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbX" +
            "BsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi" +
            "8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwibm9uY2UiOiJuIiwic3ViIjoiYWRhIn0.FQawvjFLXzVt8smtuzDYN_" +
            "2inY_iF2BdsefqC9JhDCpW_9BuAu8gM_4oe_Hy0zeU_IfhfyfStbLbEoBuLAyxriOzOd0_tfTkRJPJrg_8nPw_IurIdkFlnZ3heo" +
            "hQhGQArLaa5zV2LxPUtk197u4FGZr7FHSHVSkzgxPaGWXAC2ydJgWfu8nPe-TnTOLjJeKqQJaFxBNVl_QakIUwJeDQLZcsxMJzZ1" +
            "P3DQ5-oA7tsi2q2JoAw87TnLkB728uk7PsfIvDLFPcBVotAtsuKdCTKYl_VdJ8JyzsQaq0qT57XjMMLcEwjSU4gIiwbM0WLBPIYh" +
            "buxJJqh4koDkWh4K-ytQ\",\"error\":\"token_invalid\"},{\"name\":\"logout token\",\"token\":\"eyJhbGciO" +
            "iJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20i" +
            "XSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRl" +
            "bC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.JbxWkjk2GVvhaUCTN9-Q_wHaL8zlUsllTxLVmwy4f6EAVKwV" +
            "CXfa9cVvMFDItEX7hwCrTGKNd9cvyA4T0lP0KU1TZ6lufFmm9W6DfYsVYjCfqx0JJCQaBvEG9hyuPPQ5NrPoyaDPmr2FupZB5J4S" +
            "yJ-YH6_LvAuGXawh0iKPoCGa_BtPm43MAt0_P5P7InlHvfzMrMSIN7JU5uK9feKGOQeOP5mBYFZ1uzaKh0Fu-NBgoPErNRotoUiF" +
            "a-xacGy_OlzKwgCUmvLKZm5Rz9bEcebfKrw0oa4Ahlj7oQ09vW1qxfKCrp1HqiDgMOwvDcuAu13bQcjo2jPaR6N1Zea-RQ\",\"e" +
            "rror\":\"token_invalid\"},{\"name\":\"no algorithm\",\"token\":\"eyJhbGciOiJub25lIiwidHlwIjoiYXQrand" +
            "0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJ" +
            "pYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0" +
            ".\",\"error\":\"token_invalid\"},{\"name\":\"public key as HMAC secret\",\"token\":\"eyJhbGciOiJIUzI" +
            "1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW5" +
            "0X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGx" +
            "lLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.ffSXO6NGN1XBd5Cs8c4fmehcjLOrmtrUrV-JsGek-N4\",\"error\":\"t" +
            "oken_invalid\"},{\"name\":\"not a token\",\"token\":\"abc\",\"error\":\"token_invalid\"},{\"name\":" +
            "\"strict baseline\",\"token\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJ" +
            "hdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE" +
            "4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.nTbk9OO" +
            "nYJ0jvnurSd3BYrRGI61N-sP8nogFGkOI8KGjooSMLnDOKPlHmrS1OFIQQliKSk2Do9wK5GfVMyuSSQ\",\"error\":null},{" +
            "\"name\":\"crit that is null\",\"token\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K" +
            "2p3dCIsImNyaXQiOm51bGx9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhw" +
            "IjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6Imox" +
            "Iiwic3ViIjoiYWRhIn0._7Y4Zpe8JQPZ4Ua6XYroX3u46ErH-dpTsSyaDpXXwgemo7HIASzjy7ste7IETnad_nU4qcdv9oD-4gE6" +
            "pIn9ow\",\"error\":\"token_invalid\"},{\"name\":\"alg in upper case\",\"token\":\"eyJraWQiOiJlYy1zdH" +
            "JpY3QiLCJ0eXAiOiJhdCtqd3QiLCJBTEciOiJFUzI1NiJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZ" +
            "W50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtc" +
            "GxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.YjKLn4WZ9D8GTr7xCWthDsOvtHkW4shrOHDVLyiWN84I_bUc6RvTqOD_m" +
            "HkTFEkHwMctjWSp_zu75mTZ7buGHQ\",\"error\":\"token_invalid\"},{\"name\":\"padded signature\",\"token" +
            "\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZX" +
            "hhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dH" +
            "BzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.hWsYmI6d-aUwV_wSQKSTNWtAyFVNggwuDl" +
            "jhf3FEh_kvrIYv336xi5NfYcs_bSJYJUjV2zH-O2k1zb-hEe4wZg==\",\"error\":\"token_invalid\"},{\"name\":\"li" +
            "ne break in the signature\",\"token\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3" +
            "dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJ" +
            "pYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0" +
            ".hgQutUrKo8DjL3ZmUmYrtm1A5vrfjm6X2N8uKGZVZE4l3WFnftLBihjjbz__whzumVl5HJOPdtA9HeM_ix\\n1DzQ\",\"error" +
            "\":\"token_invalid\"},{\"name\":\"unused bits set in the signature\",\"token\":\"eyJhbGciOiJFUzI1NiI" +
            "sImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW" +
            "50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcG" +
            "xlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.IZDec89YGD9efmUXcDGW42Yq11DJT8IrTBPeseWNvpOfsUZSqdlAPzmZBu" +
            "OtUwYts3i7RhneSM6O7C83X19wzh\",\"error\":\"token_invalid\"},{\"name\":\"nbf that is a string\",\"tok" +
            "en\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGku" +
            "ZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0" +
            "dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjoiMSJ9.ai_Mp53Vp0dKbk3J-sv" +
            "sXbPkANhlzycjKaOP590ccefczk0LnUw1e4AtpO5HL-fcV-N3mhk8K-kRt2gtQNOHTg\",\"error\":\"token_invalid\"},{" +
            "\"name\":\"iat that is a string\",\"token\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6Im" +
            "F0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzN" +
            "jAwLCJpYXQiOiIxIiwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiajEiLCJzdWIiOiJhZGEifQ.Y8" +
            "v0SgabviJGbwrT8L2o77Fk2frM26G4TMMjsudvOisagCJRshvfOx05-VF1oqnAZsvghvsH4Z0MbQwoL67IGQ\",\"error\":\"t" +
            "oken_invalid\"},{\"name\":\"four parts\",\"token\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR" +
            "5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxOD" +
            "AwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3" +
            "ViIjoiYWRhIn0.9GIx-ICZJ8PZNoUtQ4ClkHauDu08fXcE8uR1WS4FgY8QtSX1-FloEKzkJkt8OotEr_cEY4jlXZg6rlJgNLNVgw" +
            ".AAAA\",\"error\":\"token_invalid\"},{\"name\":\"nbf that is null\",\"token\":\"eyJhbGciOiJFUzI1NiIs" +
            "ImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW5" +
            "0X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGx" +
            "lLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjpudWxsfQ.zt24t0awf7F7X248ABsg-RRnGo4iNUyVjo4FwgYimkEw" +
            "ny_tApvTXLzzWb5Gbd3t3H4N66yepjX7ZhMFrdeW8Q\",\"error\":\"token_invalid\"},{\"name\":\"PS256\",\"toke" +
            "n\":\"eyJhbGciOiJQUzI1NiIsImtpZCI6InJzYS1wc3MiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXh" +
            "hbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHB" +
            "zOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.i8akhCCTddl1ifs9SQUK_nIvtMOFn0LlBip" +
            "1ekHBA-ukf8c0S1PSRQnN8aVxzBBywcgniYJnMfpOUkmfyxtJvVGGl9tZc8_qzPr275h9BYs9DL9zQhoJowRzIWTcYrQjvXxuW98" +
            "13TPYcN2jeSfHB4L5hO-B1AoIkThf6lDekwKD6FimoUxXGlS2NkHhIJrEIak9-UOfSqPMtr-1MDHHJFxlkn-Qjnx3h4C0tyGUPVy" +
            "4PwzL5MSkp19K7PT2sTEQqdgXVmMP52Z_a30sklQ_OGV60X5Wjh29vms7XZaXh2MDYdOkFZIYd6ATIU9YrWS1d-xYIrxcgdFqPnT" +
            "mKVECfQ\",\"error\":null},{\"name\":\"exp that is too large\",\"token\":\"eyJhbGciOiJFUzI1NiIsImtpZC" +
            "I6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkI" +
            "joiYXBwIiwiZXhwIjoxZSszMDAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwia" +
            "nRpIjoiajEiLCJzdWIiOiJhZGEifQ.91Ns8FrXv02ExlWq6jzseuDzrQ6dmgQU3uNnIJC3YRqQ2bfsSP0jOKjXb-_dmyyX3jj4in" +
            "3cyZXw0lBlQLnRtw\",\"error\":\"token_invalid\"},{\"name\":\"nbf that is too large\",\"token\":\"eyJh" +
            "bGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5" +
            "jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml" +
            "0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjoxMDAwMDAwMDAwMDAwMDAwMDAwMH0.YI1pswd" +
            "m4FW0eXmFs7FsiNl95QKGpm5Ysmq5tFVAPgpsaZU4-kmvP77ZPSoIUnk-np89HquKtnW5VeeDZOCzgw\",\"error\":\"token_" +
            "invalid\"},{\"name\":\"byte order mark before the claims\",\"token\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6I" +
            "mVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.77u_eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lk" +
            "IjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNv" +
            "bSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.HHctSmqGc7HX3JbE_hzanaFmpLoA8viY9v7oGWj1ULVJb1CksXDTk1Ph7cgRdy2E" +
            "uoGHqQiWg_tUvH_fuhTyNA\",\"error\":\"token_invalid\"},{\"name\":\"claims that are not UTF-8\",\"toke" +
            "n\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZ" +
            "XhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0d" +
            "HBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwieCI6Iv8ifQ.Npk5xOu3W7LwfY1KgdoGxw" +
            "iR-cmlnaCo_XgJwMJDAmAj9I3wvAJVGMDbacZDEx9elWAiYrGUxdUwOhWzNqXwsA\",\"error\":\"token_invalid\"}],\"i" +
            "ssuer\":\"https://zitadel.example.com\",\"jwks\":{\"keys\":[{\"use\":\"sig\",\"kty\":\"RSA\",\"kid\"" +
            ":\"rsa-1\",\"alg\":\"RS256\",\"n\":\"nf7y-_42UTIBM4EsjFew0fAJaHSI0zBXZoQVJI7jA73YHN_n3PwTE4y-I0qbNwW" +
            "4fskPVMd_E5CYYvewjo5bMekwhMru-4Sr0UsSTB1KCTmJFaQj9iGwo1q1QK1J-78LjBx2pYfLEKoANiTqbeB5jctAJTXXrJR6dQ2" +
            "G_Z9RidYGw95qoPOTf6aXOWI1LM7Runk0nYaB5c2SG1k3zAVNwNZzf1tSCF0HRenlMgPwCqyJ9SMZBptJQ7mmu__5IyfcdeHzd8g" +
            "hiEDXUk0LORidBnBlP4DCm20uglhl1x9YDc_bC_1JDEvVzvicXtLbPKMCD0TFdtS_2rYFx5pnytiT6Q\",\"e\":\"AQAB\"},{" +
            "\"use\":\"sig\",\"kty\":\"EC\",\"kid\":\"ec-1\",\"crv\":\"P-256\",\"alg\":\"ES256\",\"x\":\"DB39wf8w" +
            "erXn6Yahl3T5FmjUe6EJwF3y628cx3TqfOM\",\"y\":\"sSIig7XdNunVc1l-ok3zhfTzWg5gr-Uvl4qnP-PBOzM\"},{\"kty" +
            "\":\"EC\",\"x\":\"tXGKNghAtNU_Bo7WnaYnWhtyHK_KNw_vj8oBF2SGsQw\",\"y\":\"RW4Ty--PcMd2HgXU9a1lLjvlA_DA" +
            "qizbj5lhxIDFi0A\",\"crv\":\"P-256\",\"kid\":\"ec-strict\",\"alg\":\"ES256\",\"use\":\"sig\"},{\"kty" +
            "\":\"RSA\",\"n\":\"xogdEgqp_-mAuiv-uFZIHTyxulbtlF-YwisC7yRliTFR2SbwEWO0YUcBL4H5a7OhLXpbPbMprPirsOUiD" +
            "C6yLqxyQqS1MktmVImkBFhCASlmcpJ1MlPEnNzlRnmueMIy0qZUSEpEjdpv58ZovnoxXTNdOvL4Xm-jxIgWrL7dFWoEsZPOGbkQy" +
            "4nMgyeeGJ1k5Ioq7VmCZjXOwuR222V1buat0ZIsVxvJRC5e7lu4ZkFOA1Z8lwi5Aa5WtzZJg0c8nqX79ov3sUruEF10O1xgE9VsA" +
            "26_WtFYFHdyje_AoHc_Dezga3scUvQndZtzFfArKTImVRF8iEzgVeaynOlllw\",\"e\":\"AQAB\",\"kid\":\"rsa-pss\"," +
            "\"alg\":\"PS256\",\"use\":\"sig\"}]},\"now\":1800000000,\"refusedKeys\":[{\"name\":\"coordinates of " +
            "the wrong length\",\"jwk\":{\"kty\":\"EC\",\"x\":\"NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxww\",\"y" +
            "\":\"4W_E7oZatcQ4JP1lF9GjK6l0fHQ5NLW1NvP7Iy3cq9vY\",\"crv\":\"P-256\"},\"token\":\"eyJhbGciOiJFUzI1N" +
            "iIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW" +
            "50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcG" +
            "xlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.D7w5vWkOWi80pRcarfqBjvbH6zeoIzyj9mEzTlBWueoA5asuo_Ne1DLQ6p" +
            "1j2E1OA66HaofmDA3HDPDJj0gNGg\"},{\"name\":\"padded coordinate\",\"jwk\":{\"kty\":\"EC\",\"x\":\"NzIt" +
            "hIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxw-E=\",\"y\":\"b8Tuhlq1xDgk_WUX0aMrqXR8dDk0tbU28_sjLdyr29g\",\"c" +
            "rv\":\"P-256\"},\"token\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiO" +
            "lsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwM" +
            "DAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.D7w5vWkOWi80p" +
            "RcarfqBjvbH6zeoIzyj9mEzTlBWueoA5asuo_Ne1DLQ6p1j2E1OA66HaofmDA3HDPDJj0gNGg\"},{\"name\":\"RSA exponen" +
            "t of one\",\"jwk\":{\"kty\":\"RSA\",\"n\":\"prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7" +
            "dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7" +
            "CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5ND" +
            "yLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw\",\"e\":\"AQ" +
            "\"},\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6L" +
            "y9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzc" +
            "yI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.AAH______________________" +
            "____________________________________________________________________________________________________" +
            "____________________________________________________________________________________________________" +
            "_______________________________________________ADAxMA0GCWCGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709er" +
            "vKgmRDGwXJSWqFuPg\"},{\"name\":\"RSA exponent that is even\",\"jwk\":{\"kty\":\"RSA\",\"n\":\"prKx-h" +
            "leSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDd" +
            "tlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQ" +
            "n8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp9" +
            "59twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw\",\"e\":\"BA\"},\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnV" +
            "zZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwi" +
            "ZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6" +
            "ImoxIiwic3ViIjoiYWRhIn0.AAH_________________________________________________________________________" +
            "____________________________________________________________________________________________________" +
            "________________________________________________________________________________________________ADAx" +
            "MA0GCWCGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRDGwXJSWqFuPg\"}]}";

    private final ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
    private final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://issuer.example.com", clock);
    private final ZitadelAuth auth = new ZitadelAuth(
            ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app").build(),
            ZitadelAuthOptions.builder().http(issuer).clock(clock).build());
    private final ZitadelExpectation want = new ZitadelExpectation(ZitadelIssuer.of(issuer.issuer()),
            ZitadelAudience.of("app"));
    private final ZitadelAccessToken opaque = ZitadelAccessToken.of("opaque");

    // The server says that the token is active, with these claims on top; a null value removes a claim.
    private void introspects(Map<String, Object> changes) {
        Map<String, Object> claims = new LinkedHashMap<>(Map.of("active", true, "iss", issuer.issuer(), "aud", "app",
                "sub", "u", "exp", clock.now().getEpochSecond() + 600));
        claims.putAll(changes);
        claims.values().removeIf(java.util.Objects::isNull);
        issuer.answer("/introspect", 200, Json.write(claims));
    }

    private void refusesOpaque() {
        var verifier = new ZitadelRemoteVerifier(auth.tokenClient());
        var error = assertThrows(ZitadelAuthException.class, () -> verifier.verify(opaque, want));
        assertEquals(ZitadelErrorCode.TOKEN_INVALID, error.code());
    }

    @Nested
    class IntrospectionNeedsExpiryIssuerAndStart {
        @ParameterizedTest
        @ValueSource(strings = {"without exp", "that is not valid yet"})
        void refusesAToken(String flaw) {
            var changes = new LinkedHashMap<String, Object>();
            if (flaw.startsWith("without")) {
                changes.put("exp", null);
            } else {
                changes.put("nbf", 4_000_000_000L);
            }
            introspects(changes);
            refusesOpaque();
        }

        @Test
        void refusesARefreshTokenThatIntrospectionCallsActive() {
            introspects(Map.of("token_type", "refresh_token"));
            refusesOpaque();
        }

        @Test
        void refusesATokenWithoutAnIssuer() {
            var changes = new LinkedHashMap<String, Object>();
            changes.put("iss", null);
            introspects(changes);
            refusesOpaque();
        }
    }

    @Nested
    class IntrospectionRefusesInactive {
        @Test
        void keepsAPositiveAnswerForTheGivenTime() {
            introspects(Map.of("amr", List.of("pwd")));
            var verifier = new ZitadelRemoteVerifier(auth.tokenClient(), 30, null);
            verifier.verify(opaque, want);
            verifier.verify(opaque, want);
            assertEquals(1, issuer.requests().stream()
                    .filter(one -> one.url().getPath().equals("/introspect")).count());
        }

        @Test
        void refusesAnInactiveToken() {
            issuer.answer("/introspect", 200, "{\"active\":false}");
            var error = assertThrows(ZitadelAuthException.class, () -> auth.tokenVerifier().verify(opaque, want));
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, error.code());
        }
    }

    @Nested
    class TheExpectedTokenTypeIsChecked {
        private final ZitadelExpectation typed = new ZitadelExpectation(ZitadelIssuer.of(issuer.issuer()),
                List.of(ZitadelAudience.of("app")), "at+jwt");

        @Test
        void refusesAnOpaqueTokenToALocalVerifier() {
            var error = assertThrows(ZitadelAuthException.class,
                    () -> ZitadelLocalVerifier.requireAccessToken("opaque", "at+jwt"));
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, error.code());
        }

        @Test
        void refusesAnIntrospectedTypeThatIsNotTheExpectedOne() {
            introspects(Map.of("typ", "JWT"));
            var verifier = new ZitadelRemoteVerifier(auth.tokenClient());
            var error = assertThrows(ZitadelAuthException.class, () -> verifier.verify(opaque, typed));
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, error.code());
        }

        @Test
        void acceptsAnIntrospectedTypeThatIsTheExpectedOne() {
            introspects(Map.of("typ", "application/AT+jwt"));
            var verifier = new ZitadelRemoteVerifier(auth.tokenClient());
            assertEquals("u", verifier.verify(opaque, typed).id().value());
        }

        @Test
        void acceptsAnIntrospectionThatNamesNoType() {
            introspects(Map.of("amr", List.of("pwd")));
            var verifier = new ZitadelRemoteVerifier(auth.tokenClient());
            assertEquals("u", verifier.verify(opaque, typed).id().value());
        }
    }

    @Nested
    class JWTCases {
        @Test
        void answersEveryCaseOfTheSharedSet() {
            Map<String, Object> file = Json.object(JWT);
            var jwt = new ZitadelJwt(new ZitadelFixedClock(((Number) file.get("now")).longValue()));
            List<ZitadelPublicKey> keys = Json.list(Json.map(file.get("jwks")).get("keys")).stream().map(Json::map)
                    .map(k -> new ZitadelPublicKey(k, Json.text(k.get("alg")), k.get("kid") == null ? null
                            : ZitadelKeyId.of(Json.text(k.get("kid")))))
                    .toList();
            var verifier = new ZitadelLocalVerifier(() -> id -> keys, new ZitadelV4Dialect(), jwt, null);
            var shared = new ZitadelExpectation(ZitadelIssuer.of(Json.text(file.get("issuer"))),
                    ZitadelAudience.of(Json.text(file.get("audience"))));
            for (var one : Json.list(file.get("cases"))) {
                Map<String, Object> c = Json.map(one);
                var token = ZitadelAccessToken.of(Json.text(c.get("token")));
                String error = Json.text(c.get("error"));
                if (error == null) {
                    assertDoesNotThrow(() -> verifier.verify(token, shared), Json.text(c.get("name")));
                } else {
                    var thrown = assertThrows(ZitadelAuthException.class, () -> verifier.verify(token, shared),
                            Json.text(c.get("name")));
                    assertEquals(error, thrown.code().wire(), Json.text(c.get("name")));
                }
            }
        }
    }
}
