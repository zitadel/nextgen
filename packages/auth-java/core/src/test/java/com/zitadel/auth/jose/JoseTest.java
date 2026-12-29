package com.zitadel.auth.jose;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.TestKeys;
import com.zitadel.auth.TestKeys.Jwe;
import java.nio.charset.StandardCharsets;
import java.security.KeyPair;
import java.security.interfaces.ECPrivateKey;
import java.util.Arrays;
import java.util.Base64;
import java.util.function.Consumer;
import java.util.function.Function;
import java.util.zip.Deflater;
import com.zitadel.auth.internal.Json;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.List;
import java.util.Map;

class JoseTest {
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
            "\"alg\":\"PS256\",\"use\":\"sig\"}]},\"now\":1800000000,\"refusedKeys\":[{\"name\":\"private member" +
            "\"},{\"name\":\"coordinates of the wrong length\",\"jwk\":{\"kty\":\"EC\",\"x\":\"NzIthIA7-RlVfp8-7y" +
            "iAC2Jn9eQoZbLjwiYUBChxww\",\"y\":\"4W_E7oZatcQ4JP1lF9GjK6l0fHQ5NLW1NvP7Iy3cq9vY\",\"crv\":\"P-256\"}" +
            ",\"token\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9h" +
            "cGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6" +
            "Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.D7w5vWkOWi80pRcarfqBjvbH6zeo" +
            "Izyj9mEzTlBWueoA5asuo_Ne1DLQ6p1j2E1OA66HaofmDA3HDPDJj0gNGg\"},{\"name\":\"padded coordinate\",\"jwk" +
            "\":{\"kty\":\"EC\",\"x\":\"NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxw-E=\",\"y\":\"b8Tuhlq1xDgk_WUX0a" +
            "MrqXR8dDk0tbU28_sjLdyr29g\",\"crv\":\"P-256\"},\"token\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiL" +
            "CJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIj" +
            "oxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIi" +
            "wic3ViIjoiYWRhIn0.D7w5vWkOWi80pRcarfqBjvbH6zeoIzyj9mEzTlBWueoA5asuo_Ne1DLQ6p1j2E1OA66HaofmDA3HDPDJj0" +
            "gNGg\"},{\"name\":\"RSA exponent of one\",\"jwk\":{\"kty\":\"RSA\",\"n\":\"prKx-hleSEya5DbtkTAnfBaqX" +
            "tD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45IL" +
            "ngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwy" +
            "ATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP" +
            "9_RUvrnxmgDSUjOvw\",\"e\":\"AQ\"},\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdC" +
            "tqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjA" +
            "wLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWR" +
            "hIn0.AAH____________________________________________________________________________________________" +
            "____________________________________________________________________________________________________" +
            "_____________________________________________________________________________ADAxMA0GCWCGSAFlAwQCAQU" +
            "ABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRDGwXJSWqFuPg\"},{\"name\":\"RSA exponent that is even\",\"jwk\":{" +
            "\"kty\":\"RSA\",\"n\":\"prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW" +
            "0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGG" +
            "umndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremg" +
            "g9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw\",\"e\":\"BA\"},\"token\":\"eyJhb" +
            "GciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb2" +
            "0iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YW" +
            "RlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.AAH___________________________________________" +
            "____________________________________________________________________________________________________" +
            "____________________________________________________________________________________________________" +
            "__________________________ADAxMA0GCWCGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRDGwXJSWqFuPg\"}]" +
            "}";

    private static final KeyPair RSA = TestKeys.rsa(2048);
    private static final KeyPair EC = TestKeys.ec("secp256r1");
    private static final String WEAK = TestKeys.pem(TestKeys.rsa(1024));

    private record Vector(String name, boolean curve, String token, String plaintext) {
    }

    private static Jwe oaep(String header) {
        return Jwe.of("RSA-OAEP-256", "A256GCM", RSA.getPublic(), header);
    }

    private static String header(String algorithm, String encryption) {
        return "{\"alg\":\"" + algorithm + "\",\"enc\":\"" + encryption + "\"}";
    }

    private static String epk(KeyPair ephemeral) {
        return Json.write(TestKeys.ecJwk(ephemeral.getPublic()));
    }

    private static Jwe agreement(String algorithm, String encryption, Function<KeyPair, String> members) {
        return Jwe.of(algorithm, encryption, EC.getPublic(), "").header(ephemeral -> "{\"alg\":\"" + algorithm
                + "\",\"enc\":\"" + encryption + "\"" + members.apply(ephemeral) + "}");
    }

    private static Jwe wrapping(Function<KeyPair, String> members) {
        return agreement("ECDH-ES+A256KW", "A256GCM", members);
    }

    private static Jwe changedKey(Consumer<Map<String, Object>> change) {
        return wrapping(ephemeral -> {
            var jwk = TestKeys.ecJwk(ephemeral.getPublic());
            change.accept(jwk);
            return ",\"epk\":" + Json.write(jwk);
        });
    }

    private static String flipped(String token, int part) {
        var parts = token.split("\\.", -1);
        var bytes = Base64.getUrlDecoder().decode(parts[part]);
        bytes[bytes.length - 1] ^= 1;
        parts[part] = TestKeys.base64(bytes);
        return String.join(".", parts);
    }

    private static String unusedBits(String token) {
        var alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";
        var last = token.charAt(token.length() - 1);
        return token.substring(0, token.length() - 1) + alphabet.charAt(alphabet.indexOf(last) + 1);
    }

    private static byte[] deflated(String text) {
        var deflater = new Deflater(Deflater.DEFAULT_COMPRESSION, true);
        deflater.setInput(text.getBytes(StandardCharsets.UTF_8));
        deflater.finish();
        var out = new byte[64];
        var length = deflater.deflate(out);
        deflater.end();
        return Arrays.copyOf(out, length);
    }

    private static List<Vector> vectors() {
        var plain = header("RSA-OAEP-256", "A256GCM");
        var open = oaep(plain).seal();
        Function<KeyPair, String> key = ephemeral -> ",\"epk\":" + epk(ephemeral);
        var broken = oaep(plain).seal().split("\\.");
        broken[3] = broken[3].substring(0, 2) + "\n" + broken[3].substring(2);
        var four = oaep(plain).seal();
        return List.of(
                new Vector("RSA-OAEP-256 with A256GCM", false, open, "hello"),
                new Vector("RSA-OAEP-256 with A128CBC-HS256", false, Jwe.of("RSA-OAEP-256", "A128CBC-HS256",
                        RSA.getPublic(), header("RSA-OAEP-256", "A128CBC-HS256")).seal(), null),
                new Vector("changed", false, flipped(open, 4), null),
                new Vector("RSA1_5", false, Jwe.of("RSA1_5", "A256GCM", RSA.getPublic(),
                        header("RSA1_5", "A256GCM")).seal(), null),
                new Vector("not encrypted", false, "a.b.c", null),
                new Vector("ECDH-ES+A256KW with A256GCM", true, wrapping(key).seal(), "hello"),
                new Vector("ECDH-ES without key wrap", true, agreement("ECDH-ES", "A256GCM", key).seal(), null),
                new Vector("ECDH-ES+A256KW with A128GCM", true,
                        agreement("ECDH-ES+A256KW", "A128GCM", key).seal(), null),
                new Vector("apu and apv", true, wrapping(ephemeral -> key.apply(ephemeral) + ",\"apu\":\""
                        + TestKeys.base64("sender") + "\",\"apv\":\"" + TestKeys.base64("receiver") + "\"")
                        .parties("sender", "receiver").seal(), "hello"),
                new Vector("white space around the token", false, "\n " + oaep(plain).seal() + " \r\n", "hello"),
                new Vector("crit that is null", false,
                        oaep("{\"alg\":\"RSA-OAEP-256\",\"enc\":\"A256GCM\",\"crit\":null}").seal(), null),
                new Vector("crit that names a header", false,
                        oaep("{\"alg\":\"RSA-OAEP-256\",\"enc\":\"A256GCM\",\"crit\":[\"x\"],\"x\":1}").seal(), null),
                new Vector("zip", false, oaep("{\"alg\":\"RSA-OAEP-256\",\"enc\":\"A256GCM\",\"zip\":\"DEF\"}")
                        .plaintext(deflated("hello")).seal(), null),
                new Vector("zip that is null", false,
                        oaep("{\"alg\":\"RSA-OAEP-256\",\"enc\":\"A256GCM\",\"zip\":null}").seal(), null),
                new Vector("tag of 12 bytes", false, oaep(plain).sizes(32, 12, 12).seal(), null),
                new Vector("initial value of 16 bytes", false, oaep(plain).sizes(32, 16, 16).seal(), null),
                new Vector("content key of 16 bytes", false, oaep(plain).sizes(16, 12, 16).seal(), null),
                new Vector("alg in lower case", false, oaep(header("rsa-oaep-256", "A256GCM")).seal(), null),
                new Vector("enc in upper case", false,
                        oaep("{\"alg\":\"RSA-OAEP-256\",\"ENC\":\"A256GCM\"}").seal(), null),
                new Vector("four parts", false, four.substring(0, four.lastIndexOf('.')), null),
                new Vector("six parts", false, oaep(plain).seal() + ".AAAA", null),
                new Vector("header that is a list", false, oaep("[]").seal(), null),
                new Vector("padding", false, oaep(plain).seal() + "==", null),
                new Vector("line break in a part", false, String.join(".", broken), null),
                new Vector("unused bits set", false, unusedBits(oaep(plain).seal()), null),
                new Vector("RSA algorithm for an EC key", true, oaep(plain).seal(), null),
                new Vector("EC algorithm for an RSA key", false, wrapping(key).seal(), null),
                new Vector("epk that is missing", true, wrapping(ephemeral -> "").seal(), null),
                new Vector("epk of another key type", true, changedKey(jwk -> jwk.put("kty", "RSA")).seal(), null),
                new Vector("epk that names another curve", true,
                        changedKey(jwk -> jwk.put("crv", "P-384")).seal(), null),
                new Vector("epk on P-384", true, wrapping(ephemeral -> ",\"epk\":"
                        + Json.write(TestKeys.ecJwk(TestKeys.ec("secp384r1").getPublic()))).seal(), null),
                new Vector("epk with a private member", true, wrapping(ephemeral -> {
                    var jwk = TestKeys.ecJwk(ephemeral.getPublic());
                    jwk.put("d", TestKeys.number(((ECPrivateKey) ephemeral.getPrivate()).getS(), 32));
                    return ",\"epk\":" + Json.write(jwk);
                }).seal(), null),
                new Vector("epk with a coordinate that is a list", true,
                        changedKey(jwk -> jwk.put("x", List.of(jwk.get("x")))).seal(), null),
                new Vector("epk that is not on the curve", true,
                        changedKey(jwk -> jwk.put("y", "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE")).seal(), null),
                new Vector("wrapped key changed", true, flipped(wrapping(key).seal(), 1), null),
                new Vector("apu that is a number", true,
                        wrapping(ephemeral -> key.apply(ephemeral) + ",\"apu\":1").seal(), null),
                new Vector("apu that is not base64url", true,
                        wrapping(ephemeral -> key.apply(ephemeral) + ",\"apu\":\"!\"").seal(), null));
    }

    private static final String THUMBPRINT_CASES =
            "[{\"jwk\":{\"kty\":\"RSA\",\"n\":\"0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zw" +
            "u1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v" +
            "-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4v" +
            "MQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw\",\"e\":\"AQAB\",\"alg" +
            "\":\"RS256\",\"kid\":\"2011-04-29\"},\"thumbprint\":\"NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs\"}" +
            "]";

    private static List<ZitadelPublicKey> keys(Object jwks) {
        return Json.list(Json.map(jwks).get("keys")).stream().map(Json::map).map(k -> new ZitadelPublicKey(k,
                Json.text(k.get("alg")), k.get("kid") == null ? null
                        : com.zitadel.auth.identifier.ZitadelKeyId.of(Json.text(k.get("kid"))))).toList();
    }

    @Test
    void refusedKeys() {
        Map<String, Object> file = Json.object(JWT);
        ZitadelJwt jwt = new ZitadelJwt(new ZitadelFixedClock(((Number) file.get("now")).longValue()));
        var expected = ZitadelJwtExpectation.of(Json.text(file.get("issuer")), Json.text(file.get("audience")));
        for (var one : Json.list(file.get("refusedKeys"))) {
            Map<String, Object> c = Json.map(one);
            if ("private member".equals(c.get("name"))) {
                c = privateMember();
            }
            var vector = c;
            var key = keys(Map.of("keys", List.of(vector.get("jwk"))));
            assertThrows(ZitadelAuthException.class,
                    () -> jwt.verify(Json.text(vector.get("token")), id -> key, expected),
                    Json.text(vector.get("name")));
        }
    }

    private static Map<String, Object> privateMember() {
        var pair = TestKeys.ec("secp256r1");
        var jwk = TestKeys.ecJwk(pair.getPublic());
        jwk.put("d", TestKeys.number(((ECPrivateKey) pair.getPrivate()).getS(), 32));
        var token = TestKeys.sign(pair.getPrivate(), "SHA256withECDSAinP1363Format",
                "{\"alg\":\"ES256\",\"kid\":\"refused\",\"typ\":\"at+jwt\"}",
                "{\"aud\":[\"https://api.example.com\"],\"client_id\":\"app\",\"exp\":1800003600,"
                        + "\"iat\":1800000000,\"iss\":\"https://zitadel.example.com\",\"jti\":\"j1\",\"sub\":\"ada\"}");
        return Map.of("name", "private member", "jwk", jwk, "token", token);
    }

    @Test
    void jWECases() {
        var rsa = TestKeys.pem(RSA);
        var ec = TestKeys.pem(EC);
        for (var c : vectors()) {
            var decrypter = new ZitadelPemDecrypter(c.curve() ? ec : rsa,
                    c.curve() ? "ECDH-ES+A256KW" : "RSA-OAEP-256");
            if (c.plaintext() == null) {
                assertThrows(ZitadelAuthException.class, () -> decrypter.decrypt(c.token()), c.name());
            } else {
                assertEquals(c.plaintext(), decrypter.decrypt(c.token()), c.name());
            }
        }
        assertThrows(ZitadelAuthException.class, () -> new ZitadelPemDecrypter(WEAK));
    }

    @Test
    void thumbprintCases() {
        for (var one : Json.list(Json.parse(THUMBPRINT_CASES))) {
            Map<String, Object> c = Json.map(one);
            var jwk = Json.map(c.get("jwk"));
            assertEquals(c.get("thumbprint"), ZitadelThumbprint.of(
                    new ZitadelPublicKey(jwk, Json.text(jwk.get("alg")), null)));
        }
    }

    private static String pemOf(String algorithm, Object parameter) {
        try {
            var generator = java.security.KeyPairGenerator.getInstance(algorithm);
            if (parameter instanceof Integer bits) {
                generator.initialize(bits);
            } else if (parameter instanceof String curve) {
                generator.initialize(new java.security.spec.ECGenParameterSpec(curve));
            }
            return "-----BEGIN PRIVATE KEY-----\n" + java.util.Base64.getMimeEncoder()
                    .encodeToString(generator.generateKeyPair().getPrivate().getEncoded()) + "\n-----END PRIVATE KEY-----\n";
        } catch (java.security.GeneralSecurityException e) {
            throw new IllegalStateException(e);
        }
    }

    private static ZitadelPemSigner es256() {
        return new ZitadelPemSigner(pemOf("EC", "secp256r1"), "ES256", com.zitadel.auth.identifier.ZitadelKeyId.of("k1"));
    }

    private static ZitadelErrorCode code(org.junit.jupiter.api.function.Executable run) {
        return assertThrows(ZitadelAuthException.class, run).code();
    }

    @Test
    void signAndVerifyEveryAlgorithm() {
        String rsa = pemOf("RSA", 2048);
        var keys = Map.of("RS256", rsa, "PS256", rsa, "ES256", pemOf("EC", "secp256r1"), "ES384",
                pemOf("EC", "secp384r1"), "EdDSA", pemOf("Ed25519", null));
        var jwt = new ZitadelJwt();
        var any = ZitadelJwtExpectation.any().expiryOptional();
        keys.forEach((algorithm, pem) -> {
            var signer = new ZitadelPemSigner(pem, algorithm, com.zitadel.auth.identifier.ZitadelKeyId.of("k1"));
            var token = jwt.sign(Map.of("sub", "ada"), signer);
            assertEquals("ada", jwt.verify(token, id -> List.of(signer.publicKey()), any).text("sub"), algorithm);
            var other = es256().publicKey();
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, code(() -> jwt.verify(token, id -> List.of(other), any)));
        });
    }

    @Test
    void verifyRefusesNoneAndCritical() {
        var signer = es256();
        var jwt = new ZitadelJwt();
        var any = ZitadelJwtExpectation.any().expiryOptional();
        var encoder = java.util.Base64.getUrlEncoder().withoutPadding();
        var none = encoder.encodeToString("{\"alg\":\"none\"}".getBytes()) + "." + encoder.encodeToString("{}".getBytes())
                + ".";
        assertThrows(ZitadelAuthException.class, () -> jwt.verify(none, id -> List.of(signer.publicKey()), any));
        var critical = jwt.sign(Map.of(), signer, Map.of("crit", List.of("x")));
        assertThrows(ZitadelAuthException.class, () -> jwt.verify(critical, id -> List.of(signer.publicKey()), any));
    }

    @Test
    void refusesACustomAlgorithmNamedNoneOrHs() {
        for (var name : List.of("none", "HS256")) {
            ZitadelAlgorithm custom = new ZitadelAlgorithm() {
                @Override
                public String name() {
                    return name;
                }

                @Override
                public boolean verify(ZitadelPublicKey key, byte[] data, byte[] signature) {
                    return true;
                }
            };
            assertEquals(ZitadelErrorCode.CONFIG_INVALID,
                    code(() -> new ZitadelJwt(List.of(custom), new ZitadelFixedClock(1000), 60)), name);
        }
    }

    @Test
    void refusesWhatIsNotAPrivateKey() {
        var sec1 = pemOf("EC", "secp256r1").replace("PRIVATE KEY", "EC PRIVATE KEY");
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, code(() -> new ZitadelPemSigner(sec1, "ES256", null)));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID,
                code(() -> new ZitadelPemDecrypter(sec1, "ECDH-ES+A256KW")));
    }

    @Test
    void refusesAKeyOfAnotherCurveOfTheSameSize() {
        for (var curve : List.of("06052b8104000a", "06092b2403030208010107")) {
            var pem = onCurve(curve);
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, code(() -> new ZitadelPemSigner(pem, "ES256", null)), curve);
            assertEquals(ZitadelErrorCode.CONFIG_INVALID,
                    code(() -> new ZitadelPemDecrypter(pem, "ECDH-ES+A256KW")), curve);
        }
    }

    private static String onCurve(String curve) {
        var hex = java.util.HexFormat.of();
        var p256 = "06082a8648ce3d030107";
        var generated = pemOf("EC", "secp256r1").replaceAll("-----[^-]+-----|\\s", "");
        var key = hex.formatHex(Base64.getDecoder().decode(generated));
        var algorithm = "06072a8648ce3d0201" + curve;
        var body = "020100" + "30" + hex.toHexDigits((byte) (algorithm.length() / 2)) + algorithm
                + key.substring(key.indexOf(p256) + p256.length());
        var length = hex.toHexDigits((byte) (body.length() / 2));
        var der = hex.parseHex("30" + (body.length() / 2 < 128 ? length : "81" + length) + body);
        return "-----BEGIN PRIVATE KEY-----\n" + Base64.getMimeEncoder().encodeToString(der)
                + "\n-----END PRIVATE KEY-----\n";
    }

    @Test
    void removesWhiteSpaceWithoutBacktracking() {
        var decrypter = new ZitadelPemDecrypter(TestKeys.pem(RSA));
        var token = "a" + " ".repeat(500_000) + "a";
        assertTimeoutPreemptively(java.time.Duration.ofSeconds(30),
                () -> assertThrows(ZitadelAuthException.class, () -> decrypter.decrypt(token)));
    }

    @Test
    void parseRefusesBadTokens() {
        for (var token : List.of("", "a.b", "a.b.c", "e30.bnVsbA.x")) {
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, code(() -> new ZitadelJwt()
                    .verify(token, id -> List.of(), ZitadelJwtExpectation.any())), token);
        }
    }

    @Test
    void checkTime() {
        var signer = es256();
        var jwt = new ZitadelJwt(new ZitadelFixedClock(1000));
        java.util.function.Function<Map<String, Object>, Object> check = claims -> jwt.verify(
                jwt.sign(claims, signer), id -> List.of(signer.publicKey()), ZitadelJwtExpectation.of(null));
        var want = ZitadelJwtExpectation.of(null);
        assertTrue(want.requireExpiry());
        check.apply(Map.of("exp", 1100));
        check.apply(Map.of("exp", 990));
        assertEquals(ZitadelErrorCode.TOKEN_EXPIRED, code(() -> check.apply(Map.of("exp", 900))));
        for (var claims : List.<Map<String, Object>>of(Map.of(), Map.of("exp", 2000, "nbf", 1500),
                Map.of("exp", 2000, "iat", 1500))) {
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, code(() -> check.apply(claims)), claims.toString());
        }
    }

    @Test
    void claims() {
        var claims = new ZitadelClaims(Map.of("aud", List.of("a", "b"), "sub", "x", "one", "y"));
        assertEquals(2, claims.texts("aud").size());
        assertEquals("x", claims.text("sub"));
        assertEquals(List.of("y"), claims.texts("one"));
        assertTrue(claims.texts("none") == null || claims.texts("none").isEmpty());
        assertNull(claims.text("aud"));
    }

    @Test
    void signerRefusesWrongAlgorithm() {
        assertEquals(ZitadelErrorCode.CONFIG_INVALID,
                code(() -> new ZitadelPemSigner(pemOf("EC", "secp256r1"), "RS256", null)));
    }

    @Test
    void keyFileSigner() {
        var file = com.zitadel.auth.internal.Json.write(Map.of("type", "serviceaccount", "keyId", "7", "userId", "42",
                "key", pemOf("RSA", 2048)));
        var signer = ZitadelKeyFileSigner.of(file);
        assertEquals("42", signer.subject());
        assertEquals("7", signer.publicKey().keyId().value());
        for (var bad : List.of("{", "{}", "{\"keyId\":\"1\",\"userId\":\"2\",\"key\":\"x\"}")) {
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, code(() -> ZitadelKeyFileSigner.of(bad)), bad);
        }
    }

    @Test
    void pEMDecrypter() {
        for (var key : List.of(WEAK, pemOf("Ed25519", null), pemOf("EC", "secp384r1"), "x")) {
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, code(() -> new ZitadelPemDecrypter(key, "ECDH-ES+A256KW")));
        }
        var decrypter = new ZitadelPemDecrypter(pemOf("EC", "secp256r1"), "ECDH-ES+A256KW");
        assertEquals(ZitadelErrorCode.TOKEN_INVALID, code(() -> decrypter.decrypt("junk")));
    }

    @Test
    void thumbprintRFC7638Vector() {
        var n = "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjh"
                + "Mstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQ"
                        + "vRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw";
        assertEquals("NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs", ZitadelThumbprint
                .of(new ZitadelPublicKey(Map.of("kty", "RSA", "n", n, "e", "AQAB"), "RS256", null)));
    }

    @Test
    void tellsAJWTFromAnOpaqueToken() {
        assertTrue(ZitadelJwt.looksLike("a.b.c"));
        assertFalse(ZitadelJwt.looksLike("abc"));
        assertEquals(ZitadelErrorCode.TOKEN_INVALID, code(() -> ZitadelJwt.peek("abc")));
    }

    @Test
    void signsWithAPEMKeyAndShowsOnlyThePublicKey() {
        var signer = new ZitadelPemSigner(pemOf("EC", "secp256r1"), "ES256",
                com.zitadel.auth.identifier.ZitadelKeyId.of("k1"));
        var jwt = new ZitadelJwt();
        var token = jwt.sign(Map.of("sub", "ada"), signer);
        assertFalse(signer.publicKey().jwk().containsKey("d"));
        assertEquals("ada", jwt.verify(token, id -> List.of(signer.publicKey()), ZitadelJwtExpectation.any()
                .expiryOptional()).text("sub"));
    }

    @Test
    void listsOnlyAsymmetricAlgorithms() {
        assertEquals(List.of("RS256", "PS256", "ES256", "ES384", "EdDSA"),
                ZitadelStandardAlgorithms.all().stream().map(ZitadelAlgorithm::name).toList());
    }
}
