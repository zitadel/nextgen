package com.zitadel.auth.jose;

import static org.junit.jupiter.api.Assertions.*;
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
            "\",\"jwk\":{\"kty\":\"EC\",\"x\":\"NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxw-E\",\"y\":\"b8Tuhlq1xDg" +
            "k_WUX0aMrqXR8dDk0tbU28_sjLdyr29g\",\"crv\":\"P-256\",\"d\":\"SeQco22dzKIv4TDhOk-VKHTg0QBZDnPIdKs_0-S" +
            "4rUA\"},\"token\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0c" +
            "HM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsI" +
            "mlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.D7w5vWkOWi80pRcarfqBj" +
            "vbH6zeoIzyj9mEzTlBWueoA5asuo_Ne1DLQ6p1j2E1OA66HaofmDA3HDPDJj0gNGg\"},{\"name\":\"coordinates of the " +
            "wrong length\",\"jwk\":{\"kty\":\"EC\",\"x\":\"NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxww\",\"y\":\"" +
            "4W_E7oZatcQ4JP1lF9GjK6l0fHQ5NLW1NvP7Iy3cq9vY\",\"crv\":\"P-256\"},\"token\":\"eyJhbGciOiJFUzI1NiIsIm" +
            "tpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2l" +
            "kIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmN" +
            "vbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.D7w5vWkOWi80pRcarfqBjvbH6zeoIzyj9mEzTlBWueoA5asuo_Ne1DLQ6p1j2E1" +
            "OA66HaofmDA3HDPDJj0gNGg\"},{\"name\":\"padded coordinate\",\"jwk\":{\"kty\":\"EC\",\"x\":\"NzIthIA7-" +
            "RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxw-E=\",\"y\":\"b8Tuhlq1xDgk_WUX0aMrqXR8dDk0tbU28_sjLdyr29g\",\"crv\":" +
            "\"P-256\"},\"token\":\"eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaH" +
            "R0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMD" +
            "AsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.D7w5vWkOWi80pRcarf" +
            "qBjvbH6zeoIzyj9mEzTlBWueoA5asuo_Ne1DLQ6p1j2E1OA66HaofmDA3HDPDJj0gNGg\"},{\"name\":\"RSA exponent of " +
            "one\",\"jwk\":{\"kty\":\"RSA\",\"n\":\"prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasI" +
            "lUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9Q" +
            "nchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9" +
            "y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw\",\"e\":\"AQ\"},\"" +
            "token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGk" +
            "uZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh" +
            "0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.AAH____________________________" +
            "____________________________________________________________________________________________________" +
            "____________________________________________________________________________________________________" +
            "_________________________________________ADAxMA0GCWCGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRD" +
            "GwXJSWqFuPg\"},{\"name\":\"RSA exponent that is even\",\"jwk\":{\"kty\":\"RSA\",\"n\":\"prKx-hleSEya" +
            "5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88" +
            "kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1H" +
            "jc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZ" +
            "uoZitJRHPisaP9_RUvrnxmgDSUjOvw\",\"e\":\"BA\"},\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiL" +
            "CJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIj" +
            "oxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIi" +
            "wic3ViIjoiYWRhIn0.AAH_______________________________________________________________________________" +
            "____________________________________________________________________________________________________" +
            "__________________________________________________________________________________________ADAxMA0GCW" +
            "CGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRDGwXJSWqFuPg\"}]}";

    private static final String JWE =
            "{\"cases\":[{\"name\":\"RSA-OAEP-256 with A256GCM\",\"token\":\"eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMi" +
            "OiJBMjU2R0NNIn0.lNWKiho2zRMLOY7SpItfwKMpCv__2hVgbCUDYiPW-29M_aYNhSt9G67oLkmOK49_Ieg0UM0dQOkDT1KbHLE7" +
            "6sRR01gpdevySY-Hp9G_XRhCLIbBsvBWDy1ude8K-IOhgX3EAuvmi5GtjJkMkI48U4fGEfyljjKVdtYsu80PMpR2Z1KzMgYHBrG9" +
            "QUTqxonSv6u3eUGASjxnCW0ibXTn-IAf_9DM6_wStG1k1z3l-oIfoz1Fi4SzsxHoPnv9nkFlIr2llCFLFDYqgl9G1n-_xUkF1Mwn" +
            "Cfng4oDenqm5QBVhH68CL89K34RbNE7p2R14xH7aIUi1gGNc8gGBLaqFUQ.hlwyyiApf4dO4vSQ.DakDlCE.6WI-Z0YP15eP72Ya" +
            "_YbDtA\",\"plaintext\":\"hello\"},{\"name\":\"RSA-OAEP-256 with A128CBC-HS256\",\"token\":\"eyJhbGci" +
            "OiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMTI4Q0JDLUhTMjU2In0.XSsbf__dvzJGZX14Cy4lsLVCr_IHzBTh1C6VT3t6hnX_47P2" +
            "tb0q2JngBvNEqgsxLcFGyv6YemR4FfC5mLIyY3pnuRmzhaJ0UGYvu5D8iGdZDX8pBYkWgxJwA0YE0v1iGcKZBjkPtcdDJIjoo9Pz" +
            "XRfKPhSZzu-ptMB1nPUtppiO1S1zzNJ7ZBWk9S5m303wDurBLUB1A82WRgsip_4e5lM6cHwEf_7pARHYHFJBzmzEPmEhcAdmaooV" +
            "1-Wh8TYFLLiOF1IReiVoHG3gmhVuWuNrZkLn_IZXxAIb5_giYmcM0YH-46WqTaVq8H9_rxMkG7cLDS1alXMMr1iM7FO41A.MR6cr" +
            "pHmnFWhSt5M0WInsQ.2S-j2sLBSvqNMK_7udxFAQ.2jq2X2sj_6kP4nV9uL-7QQ\",\"plaintext\":null},{\"name\":\"ch" +
            "anged\",\"token\":\"eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.lNWKiho2zRMLOY7SpItfwKMpCv__" +
            "2hVgbCUDYiPW-29M_aYNhSt9G67oLkmOK49_Ieg0UM0dQOkDT1KbHLE76sRR01gpdevySY-Hp9G_XRhCLIbBsvBWDy1ude8K-IOh" +
            "gX3EAuvmi5GtjJkMkI48U4fGEfyljjKVdtYsu80PMpR2Z1KzMgYHBrG9QUTqxonSv6u3eUGASjxnCW0ibXTn-IAf_9DM6_wStG1k" +
            "1z3l-oIfoz1Fi4SzsxHoPnv9nkFlIr2llCFLFDYqgl9G1n-_xUkF1MwnCfng4oDenqm5QBVhH68CL89K34RbNE7p2R14xH7aIUi1" +
            "gGNc8gGBLaqFUQ.hlwyyiApf4dO4vSQ.DakDlCE.6WI-Z0YP15eP72Ya_YAAAA\",\"plaintext\":null},{\"name\":\"RSA" +
            "1_5\",\"token\":\"eyJhbGciOiJSU0ExXzUiLCJlbmMiOiJBMjU2R0NNIn0.oSzRwxjnm7UNw2i2x_Pp9jf6OffHSODfXjN2AI" +
            "CZJQoYKk-JWjo3GC-WiJ4YIQTHTNo9rFn6AyeDTph1ia07ACj0RI6Va_iLFq8L0ZYucxldKJpzm88Os1cAyxaI9WonehlJvPLlh5" +
            "JPNaTBhSQ2RTScmJU5paTH50hk1O0WfcsT79v-MOwc3-6htUvkxV9IWZ-SvN9ned2p2WPhjJQ6dbcrQAG4UwuJ8P8L7SUt5oenRd" +
            "xSLUtYLXfd24dCxao4vzIiFqc1ezDZKRSDPNKBGkIR_c2msMxU-GDBZdlaG1Lx2TKDgYqnQGYtEV-BeKZV4a54a4q2yzCgzxHnbc" +
            "zxUQ.OnjuTllcOCjWGncM.mVVlRK4.P49meSu4hYS99mkdV5Otjw\",\"plaintext\":null},{\"name\":\"not encrypted" +
            "\",\"token\":\"a.b.c\",\"plaintext\":null},{\"name\":\"ECDH-ES+A256KW with A256GCM\",\"key\":\"ec\"," +
            "\"token\":\"eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQ" +
            "LTI1NiIsIngiOiI2czliRXotVTFOT0pSRUZfekx3Tnk3cExFWkZnNXNmVlJHc3NIVlN2TGpvIiwieSI6InpPaFhBcEtaN3N0Q0Ft" +
            "WlVlYnVmWEdZRXNsZ0Z5WmFSbXMzaEtLelFsRFEifX0.294L1YwGWMjaQMKIyYpmfT2kqkPlZcq9cZRXubGiWAoz1stzMHcSSw.A" +
            "kFiC6mQIfd7GpLM.ea8SCE4.xaZKg47d0_fnqLycliMs5g\",\"plaintext\":\"hello\"},{\"name\":\"ECDH-ES withou" +
            "t key wrap\",\"key\":\"ec\",\"token\":\"eyJhbGciOiJFQ0RILUVTIiwiZW5jIjoiQTI1NkdDTSIsImVwayI6eyJrdHki" +
            "OiJFQyIsImNydiI6IlAtMjU2IiwieCI6Inh0VHZaM1QzZnJadDNEVGo4QndpMUxVczJGTjVpU1pMT2tiSUk2MVpCUkUiLCJ5Ijoi" +
            "Q2dzQVNXc2t5XzlfY0stZUpieEZjR3VjRXR4b25WaGtQMWtObzFjX05DNCJ9fQ..5-iJhvN_BsfuIxRV.ZtvQtgE.d2_eh1_1QpW" +
            "L5oQhiaykpw\",\"plaintext\":null},{\"name\":\"ECDH-ES+A256KW with A128GCM\",\"key\":\"ec\",\"token\"" +
            ":\"eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkExMjhHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsI" +
            "ngiOiJ4YnFaZXdLWDAzNklhZlh6SVBSQmlMcU1sTnlXa0ZMQWNza0xIWmVoWFhZIiwieSI6InRiRF9qOHpCTFJzYzR3bWxDM2M4Y" +
            "0ZFejl1M0U5VlhraUd2VGdvWjcxeXcifX0.9Sfjo6_u31aX1p0ofP9sExh9d93QtAlw.IOUPa3hnRTUNJCtM.rlqe-e0.KdHv2U9" +
            "xwwxU35bN9Wz62g\",\"plaintext\":null},{\"name\":\"apu and apv\",\"token\":\"eyJhbGciOiJFQ0RILUVTK0Ey" +
            "NTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiI2OVoxU0hVMEdXbEFZdEVr" +
            "Y3VMRXZCRWZia2tOOWdwaU5iRWlXbEdrUzJBIiwieSI6Ik5zUklrYkswN3VSaDdtSTRSS3ZlLTB5N2N1ZFl4VnMzTW1fODc2b0kt" +
            "c0kifSwiYXB1IjoiYzJWdVpHVnkiLCJhcHYiOiJjbVZqWldsMlpYSSJ9.-w0b_VoBI-d_T9Cr_WQdEuKDI6WCt8yOnM6jDx0OU3y" +
            "aiNKGSzIVOw.73kTh1yBFcJe2k4E.yBGFh7I.d2ODFTcqaAXIXarqbA-KHA\",\"key\":\"ec\",\"plaintext\":\"hello\"" +
            "},{\"name\":\"white space around the token\",\"token\":\"\\n eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJ" +
            "BMjU2R0NNIn0.HwmDfYYNuTH3bAyx1wpk6GpA6xoSrxQJYytUol6MOYCL8xXjgizbTcpENjsmkOaJ8KD3Q2nnM8VQhSe_HsMiBJI" +
            "wnsqeSQN2aoMxEO_ckQfyQcirYhV-tUaoOMXg2pbCfBN3n32vPCOh2GZio48N2KF99Y6pN3O_lbDhVp-5eV8tCg0iCysI04bh9aq" +
            "SvoD9mRGcEhdNBeXJGwejN0kyaz6iqHxylj30HP40SamzHtIT2KtBEGV82PRCjM6j-HZochZypIVDRWGbIpj-E1vyI66f9hHw97C" +
            "HMxWlw0Z5q2TYNIp9J0Z6C6S3cbGEeF2xZge75Z8mIIsYbBIqoeL-OQ.dokcqlZ-Psxedngk.HJUEnM4.XTO8mC7IWm9tkO-oSGL" +
            "0qw \\r\\n\",\"plaintext\":\"hello\"},{\"name\":\"crit that is null\",\"token\":\"eyJhbGciOiJSU0EtT0" +
            "FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIiwiY3JpdCI6bnVsbH0.tImiGm7DHwbdt_kdCRqNPi0vvjoHDv-P2qD3N-zgM79rUZATjc" +
            "kAqnFjPOVRfXyMp9UnuMl--GZkgfaUwjLm19ykYjBdz5izffspz9S7it6yeovxCQhcft24wqK3HF_tWnZOGRvAYRC28hzDtyGHxd" +
            "4FmkYiylb2RcURMORoejUtlGSsLIF3XBV2DyJlCPBgrX9vLrk6-iWzlYuqoZI4J70uqixGib8iexlnDRL4TFWQbZ1-kwsunI9L9i" +
            "t0Ph7MjLANhChd8CW5UJOX9RVcJwF61sZRjL_f51vQ-gK6B7TXCWF0fqjM62h5bwVUdO-Y1JcNSopUxrZt7TIT0SlMFw.-sNh8j5" +
            "BNRPBTiTM.YpNCCUU.bmFzOKPXqwn3g7F-usWv5w\",\"plaintext\":null},{\"name\":\"crit that names a header" +
            "\",\"token\":\"eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIiwiY3JpdCI6WyJ4Il0sIngiOjF9.TdjrhUjH" +
            "jCLmNNeUzFxhVl9x_bFPzeeym0gd84Yw-0a-inG8Lgqd5XKNsJvA0sji-4VV_fXx1d99JaNMV6hmjy4lDM-5bXKlIF36VM7KLins" +
            "IMr5szsDAsjPXSntApf_rex4pASRSUguct1b7Wgk7UbNRE394ozCjagAEQX68FOcsGu2M2CZXPi8bVxMy2NX30PkoRfIeC-_3Zg4" +
            "yTmblvial5jfvKqVXkgYWwLRRao2x1mHfP9iPo2PUMyUb6bp8egE02C1MpnrjrJ6iPR5tYqUTrQEWTioCxNiiF5btkKx3GNQ5Xxq" +
            "UBMowleECcaRgDrp4SY7vdAlzwSFdQ2crg.Xq7tgE2Via72l_e9.WAK_yOU.ros4cKKMO8rOPK0M94PmqA\",\"plaintext\":n" +
            "ull},{\"name\":\"zip\",\"token\":\"eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIiwiemlwIjoiREVGI" +
            "n0.PCyWOwkhqoBZA0rip-7NhdcM1e_qlWD8QwJXbRBiq5IOBDSv3KLzLeONu3mE50pAJqZfE-ifXrBYCKUMzkEFgjplbWw9uPZ_7" +
            "bk0-IgTxRVaLCkSef18mSyxjUx3SDgFWH1BFUtWFVUv7MfTwjx97MUCxtcSN8e_psAtrCOzBCNNX9sG_WmrO1dnQAz-mguLw4K94" +
            "J3TxwxP6dwyfmW2v5qseVouKEIPe08GmJmtpOVTMgG3RAF-QEaaH8fGNR3ZhotmIEUXpb4vBEPOy0kXNzjdaz3SYwU_blcbNxW0o" +
            "CnFaFX3muUzWaaw8OJKDYt9EjUbpMrDkl3Rq6mshZbJbQ.XAjsNo6llXb2m86k.iHKxjdI.qKII36OtLDxSkx6EmPY3MA\",\"pl" +
            "aintext\":null},{\"name\":\"zip that is null\",\"token\":\"eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBM" +
            "jU2R0NNIiwiemlwIjpudWxsfQ.ZvSXXnlCO228wwhiWZO4JHIiiKHCghDfXTW-ZfWFniXYhZpPyir5PelaDvUTbwhHp5DybqclY4" +
            "DwD6wSGlYPMwSz5wxFfxPE91UsA9wnXZXmGm9UBADCAVm2U-ce9iaWTnA2rlCw0grXzY2ham8TaXPZBV1CBnZrHmFCTbpNJ6jopi" +
            "S-xQmImVJeRzoIxd7BeajBHvhrVsM6Sve6_B4orvG5XaokgjEu12V_0i3JbTVKbkPSA51SJAkQJkoSuy-UQzilDcEwFBzVZOz0Rl" +
            "Rj1ALIUUBqyWkiPc7W-S56IzlPbOlB8JaNw8F4h33XLtnotnQZZKEAoMgEj1orPBRy8A.6dJOLoQhL_ibmh5v.2kPDO3I.AgONRz" +
            "x4V140i_hktPjSBA\",\"plaintext\":null},{\"name\":\"tag of 12 bytes\",\"token\":\"eyJhbGciOiJSU0EtT0F" +
            "FUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.B2k7v8E1Lmu3wlJHO7EMqQRK3fyv8CnZDo2NopVHKc-GQItee8bSGV-LZuJKtp3DhdA" +
            "Iu3C1tKIwVlgD6CP1EgQwO6eWc7jDwRFPwFDp0vR1aURVwvQBkU2MfWRTyyZCSnvRpXbfoYcQWpC_eo_o1752a-cfuN75TpffnjN" +
            "Z9ugpSK87Lq7miorAqcsKqXdy82svz0qa8PcOYzUJtkpr7WJH65LWXGDWxqCRDOCnYpNChjDdR0YHQpWbbQwPDdJwHs0vI0sn7gz" +
            "gSiBiDY-tPYm7l6mqnZDjm7YcjRunA_ZmjyYcqcRnMziUWtkqC5TiTYkipE9WqQncSwLsbXph4A.EDUym0TblaFpKzOu.MXbTvWg" +
            ".TqtUBYVnbjQn0fs4\",\"plaintext\":null},{\"name\":\"initial value of 16 bytes\",\"token\":\"eyJhbGci" +
            "OiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.oBfpAWd7OabrDkhpN4D5p_AZRmGTUsJ2X1dXX7jHR97J5-8zk13g_CFZ" +
            "hVVB1b1ivuk0hKzs3xdnv0fc76XkWdr4ZmQfzIXUOQs90WZXVqKAAy_2Xl17ttqv49VqYb-uGky2ixEc4l-bPYmB1x_6XwRFxz8Q" +
            "JaqMAizsbkDjZ4KcV-LIvbfw85_Cc-Jz5rnEZqJsH8jI-hQYd0ho746959x66FV8kaSopVDXskWNzvsugLW9hzYEFRePnkdApdK5" +
            "ZMu5J87JgntnGhoeaKLhBfEfzULbrQtGwvYPvhEn5QVc83QWB7iA3TjFSWMUDZlAwKpGvVvEmEqBdsDkzRvYqg.Ukv5QUOSq9oZw" +
            "_XivvykhA.OafKOXo.QKSjXD6TQ8nAGtTZLdhRBg\",\"plaintext\":null},{\"name\":\"content key of 16 bytes\"" +
            ",\"token\":\"eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.Eo97ILvKwZyzwSJBUE2QHuHdyFVp5S3auaD" +
            "x2CoJFlACfvDcI8fgJa5b1GVuJVXlMT9fH60gVT0HoYpWrUb1TQ2LbadFNZvdcrsHy1S_6aDTPo1eEg0Vn33SLCQIGsIKtdXZcoO" +
            "OR3o7QS7xpY2w6kVRewUVYMM4QiBN3rubB0_jhbSNoz7wRwBNMZG1J2coEyAQ9qvrlZjU0TOscILWNJlgc6D82MOS5svvqEk44mb" +
            "eeAs8nPkKC4StCOMAuyMCxcjnj1ebFvkHSjIHVUg9prWCRJhhtpPxOp5t3uyZ-Cvb8EUG91jvJWxEdk_YGyKbSBCXspUOgnKJsC6" +
            "wLPhqTA.AaAANc384bMyL-4X.yTDayqM.hAy4tmpwKMjwlQpnE-64CQ\",\"plaintext\":null},{\"name\":\"alg in low" +
            "er case\",\"token\":\"eyJhbGciOiJyc2Etb2FlcC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.0m4YxAYpIIjD3B9PlOXofZoDZt" +
            "X2PFX_7bJvzKc52U-3gsA5Kz0Bc5807qwNOP1p7v5svaLL2r-QBdYaYuyRf_YvsGysoTR1PL1Bvjj03j43Pcd4jH9osNoyUOHCSj" +
            "f6KNom2g7yruEBxkGiACfrFajeQTMPYS6i8Qp3jDraTYABjHg30W2-05-k2dsj_DUh5jvUA-knBTSlljtXvUc8Z-AVjORwc1_JXg" +
            "GcoXTad5CaEWDi4yMQZ9Fr-B_fQSzkHL3AdE9Vxbsi-H0OfruAzmgirmnZ1jTIUEKy89JOdhQhnJZVObCAt-FosXTt6m5NuW0TQ3" +
            "TRMPNCDA8rgjYpZw.Omjp7WkNNcBCUD1O.9CnpYpM.-JjRMekkuyTzVYWGwKjKow\",\"plaintext\":null},{\"name\":\"e" +
            "nc in upper case\",\"token\":\"eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJFTkMiOiJBMjU2R0NNIn0.sZDLIJ6LxtjZXmDgp" +
            "B7qTJe0DZaQTcZ9aE3MCbQb2ENreWTqx05OW7Y88-YiKMdhHbhZMtfyHS__iD07cHSlNiIoOBnAds6mjw1sV8aYFp2G5Ds0FoqLd" +
            "i3tPFXzSMyxw-ftGec5U22mcNtlbNobzCtaO8Yyjgk4dTllHm7LQeIhrJNJs9Ip98OhxpFBTKMo-BLr-jrD_PeBBsndFo-yH68k_" +
            "bCIY7N9KUpvkVnZ9Zg3xYekKCDJ6UX9cM-0vBqYSjI2KovWMHfxKKnoCEYb4hifJ3iBAi7RMTUk_rcNBtHPkM1n5xTNMpXWdhzpr" +
            "6nfmO44abtncG_eUCBrRoi28g._UwVhBOttaI1A-8s.P-iXdzU.x2GErtaMvqye5a3GSooejw\",\"plaintext\":null},{\"n" +
            "ame\":\"four parts\",\"token\":\"eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.b9bJw6tea_AT2Tr" +
            "UNL-jmeJliRQdd9l_cVsMjdb-ml1VW4s1Ky--SkWWpjAdd0pNTPGpt1FUeKDmN7O2p-mNXQtllcvEcIh0v3XQAXWe1vzqt3dOdOa" +
            "aRmg5GjIcqtubxmhgjaILHkchIqPMnxG7KPWcDUMUFBRlRYmk7tNe5ssc7SRZFkAEPbAoUcqOZXBP0qXLZIuECJ3Zp0BNwZ2AypM" +
            "7ywyu4vBldzM3XqZMLbwszVHmy0ZtOVhJ9UL2HaNh446fmqUsM7Fzw-VZs-3z065Zgz-rOylYdKXfnveuOM_O0sLbqRORqsmAudt" +
            "wvLQIrfYOK49jEgHbSvSpaZ4i2g.0xZaLzOEHQjlmdrj.fpkti2Y\",\"plaintext\":null},{\"name\":\"six parts\"," +
            "\"token\":\"eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.oP6qkUW6Lrq5aQAbLayrZGgYBEQBQ43n7kZB" +
            "sP8FAjK6TjLrEFUAvrTa2XmK846oLmu2w_TcaKEpzxqNuNx1tR8MUVUbBDwysu2YgnxndFUhcCYRYvVi8eHzF_yGR9ETCvt_da0y" +
            "Q9H-Z3GDtzekBgU0l488At1CV9eVyUtpCCAenhqIyS_YH1PDQ1KGxHn9qt2f09i52jTM0qoSgqlb-wAg_RFHdg4yw4Uv31ruUAbL" +
            "cIsvjtu5h_S5j7MuRJdtGzeq0qV0v9rJ4OErBAmX0RjdTnBXM8Cj_hvYJy71-ibrjzZBTDo7dqVZzf6mau5ydZ5d1u4FRsTJ9naP" +
            "EGT0wQ.MTNiAhDqx31j4Y6u.8mIox0Q.bFWyATC8P3uyYyzGxP1qnw.AAAA\",\"plaintext\":null},{\"name\":\"header" +
            " that is a list\",\"token\":\"W10.27KPwVMxDUWNi3YjV8SD35q2HqD6UFDHN4meIMAFMDfAltYwWJ7VcyJVa9SY56uTQ6" +
            "ngUBh3jysZbBPsjrfioVbXvD5IX2NUtmiPolXYcHxatM70nUYPhf9bMpcE_ZO4xTsqKH-Fgltb1C6Ye-G6p2QgwhY-8jtvqgnVvm" +
            "SFR5zeRe0cv4DLqLxhKgMajVCrchwGvenUJhYQal-OT0TI2da9dHEp9I2x9iXz5WDvyVo7bDxAEc_JmkyxoysfZam3QU6owEREva" +
            "6f3QAkIIZhxJIAuO_8ydToj0BeAwdRP2p7t5ebn8Dz9E2Wub6g7AvxE9Y5EAo6aUVa8h4tKHjNJA.hCVD125BMpGdXIxz.AqfTrz" +
            "E.UfIBQI-7rb-ATEmAXMbZRg\",\"plaintext\":null},{\"name\":\"padding\",\"token\":\"eyJhbGciOiJSU0EtT0F" +
            "FUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.QR9YmYF0kQhBtegy5A9qwVFuq_lErwKObRsNV75fYhnGFZLMYKGMy3g3FGtjqfvRqSu" +
            "XiNU6YHWkV7MYvKRizlae4tSzOSJpSHnoIGBGHV7j8C2Py_n0nfQrlhcJz-vsKdVeVwTGwFHFF1F3DOPv6KYsFFM4EwWapAooiFD" +
            "n5dsTxmrrZI5Xih5KACmaEBtGs1gnxGL1wfJvxuvHlZIwr-bAvMHUAynDo1yjxVEmYluuhjzSs24myCp_pYjAguQb6YzrrDA8Jea" +
            "bhIm78cYmGv-2b08Q_RPkBc6QQ_2K9KcqhMByUi2seGOhWiG57U2gjsIONHjlbARwCLD2Ik4OWw.tEdUVgDyEpdZ9eWV.mbhxKu0" +
            ".RSr1yqndMyyCg2MM4z_90g==\",\"plaintext\":null},{\"name\":\"line break in a part\",\"token\":\"eyJhb" +
            "GciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.4WG7zGl1oIHJoKiSJWN7EexZtgNLjZdws0TgN4-YYYPdMtYKfo6aF" +
            "06OwV90XpKnXocs5M9MruHUMP-Y4G_Hrd-GjcI0bBrTwQQugsOWtprLYARhEMWkuxtgwhzrlfC1_HlaztuN3msOBPj2a6kNY1M8X" +
            "eodYeBAiAyDDBXWDMvXRgXlYP1xDl2sR78Zo2iDYZ1Md8ZhUt3Yr4dQlfw5Jl_zza4LQjFTyaIplRc5qYInAbgm8x8s51cy3WhLK" +
            "iI5hJ89_mp07hAWzV3gxkI8Z62p0lPrg8T35kJxEESmxDDJLN49d_kVOTtUfk1K7dQiQsGw8pn1FNwhvxuOMjjGMg.AHzwGt1_Xc" +
            "9w5y2L.cE\\nz29Zc.XpG7iTtD8pxZQK8a-BPCSg\",\"plaintext\":null},{\"name\":\"unused bits set\",\"token" +
            "\":\"eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.N8vw54YrL7jRlDZmeBq8BvceUQyOIHpO9E-Dj4cWyRm" +
            "85_bzuCRqWIqULXlhcy-RsvFMZyEfsG5_oQyxGJhegP0TP6LWDxCuv9-0ujysFEIgxnoMeWgn8ewzZDrl1pB863YJNaqSC9RB29Q" +
            "XGMAwoz1U4803bF82EW1XVPWymwsznadCtu8gL0su-IwfJknwbJ6z0050lKwlugJZ54aTkhG5RLf28rx_SbvAaSb2l6uWW4edo7C" +
            "PduqT2ZElghB1fK6b2SAcrLJ53-nJgE56vCS3fnaOC_KQmiWYjgfw56VDMWLkvpWmQGUL8cWnHB1BKz1-8SSu5lQt4NTS62q_3w." +
            "RoKD57fJHYNJPgyW.FkUUKRI.PjOMhnh5XvSRLZsyJeCTrB\",\"plaintext\":null},{\"name\":\"RSA algorithm for " +
            "an EC key\",\"token\":\"eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.AZqXkJTuza4p2xC-zQ0ZADoi" +
            "6fxmsThZWf8_ojzeb3_PoVGt2ugsJQMpUt1rpymqq0bHSBZ_8ItgbSaucEJow0kO15iXVf90gNI3K5ru6nYp-Ktj-5V6pnaGMph1" +
            "uzq6wcqPWcwsriEVdD8ANxV21vQcLoD_EkncMrWW9I0M2N0jsMqq6J20WTgjBqy5QMYozd6Lg6Has0tarhMqUI1Ap4akqhFY59wR" +
            "yHrV-5jaDMvIhveZnTNCSw7J7GIIFEvJIgq4rMsq3kzUaAadLBLMexMARU3rRl9sONElDkA1OO7waPrNi50321rkt35P9GOx0gxM" +
            "x6KOEWYDEDhyRiIJlg.e-RfOvalKFqzI7hX.wNuagMQ.RZdE5AoN4RM8NHVR7lLSOg\",\"key\":\"ec\",\"plaintext\":nu" +
            "ll},{\"name\":\"EC algorithm for an RSA key\",\"token\":\"eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6Ik" +
            "EyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiJST1JSVUdQZ25zOUZMdFdzYXNEakFfS2twdEJHUT" +
            "d6UlE0bFJUcmR0UDFVIiwieSI6IlpTVVBkM3VpQTNaYk5qWWVCYnNBYndfbDV4V1JHSTZrb1Z4MHgzSjhKLWsifX0.mc7lPCXMie" +
            "MUHnqvufsq4166Ja6iVY2DSjaOVtMY3CzSiiDQRZWEQA.20g1c4dRYrJBBRew.jQydw9Q.xEyQd8pxRMOeCeeerU4JdA\",\"pla" +
            "intext\":null},{\"name\":\"epk that is missing\",\"token\":\"eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI" +
            "6IkEyNTZHQ00ifQ.uby8wMDHnBRcUDuEV_x7wABJ2XnBEjVSLpoR0s2L1eHe_qwoxKnp6g.XXvtSorxu-L_GDe7.4Yuus20.aw-S" +
            "uphOjDyl2Y_O0Mw83Q\",\"key\":\"ec\",\"plaintext\":null},{\"name\":\"epk of another key type\",\"toke" +
            "n\":\"eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiUlNBIiwiY3J2IjoiUC0yNT" +
            "YiLCJ4IjoiTzJpdHFPcXNBTDVhMDhqVlZ6QzRHZHJmVW42VUwza2xLRGFlMHNNYU5HSSIsInkiOiI4Uk1udzlESURkLVo2T0lHcU" +
            "xmSHpLZTlBMGotbG9KTjFxUWZlZzIwZ0pjIn19.Hh5PriiJOVD_lmmbdj1FQv7WBwiuAx1B7FyBAKjbBX1bNyV-ggVxVA.z_60rw" +
            "2FjWoKPxR4.lAAQ9qc.JjWOnEi_NERHjrG8HIYwmw\",\"key\":\"ec\",\"plaintext\":null},{\"name\":\"epk that " +
            "names another curve\",\"token\":\"eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3" +
            "R5IjoiRUMiLCJjcnYiOiJQLTM4NCIsIngiOiI5d205MWNBbWZyZmZWQ3VMWmZOR1JOUThpcE5Ed2l6ZTNfeTRKN2tRMHNBIiwieS" +
            "I6Il9HSU45MGpjaGZkb3ZmYUNfNkxldzdRWkQxUThZWmkyRTg0eUZhSlI5R1kifX0._e9011afPYHhtZDj291ODbedHPKpisKY_r" +
            "ykwPYNn-k7S4m32Yvxkg.Xm5Q9BY5GV6Irdem.8R2t6KU.5630i55aGpyiUkWUfdTmRA\",\"key\":\"ec\",\"plaintext\":" +
            "null},{\"name\":\"epk on P-384\",\"token\":\"eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJ" +
            "lcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTM4NCIsIngiOiJsMUFFczRYcER1NTV4UGNFdVlvemI3dUl3V2xPT25lTE9WbXNwZGM" +
            "4SE9CbTFJeGU1NWtvb2EyVzN1TDN1am5DIiwieSI6InkxZWszQ2pjaTIzOS0wSzgyaXlIWjdseWVTbHVCQ1Q5R3Ita1VRYmZzdmt" +
            "qaFdGSF9wRmhPSm9CYzY1OGFBU3IifX0.IzXVxCIIYfJZ61z_nIHxoXy7wbsDUlbo5c_jAeylZa5BIp0kiq-BLQ.B6ja07CKktmi" +
            "B3kc.EGd1e2g.ctNuaSmpNtNq9aVrW4AdMg\",\"key\":\"ec\",\"plaintext\":null},{\"name\":\"epk with a priv" +
            "ate member\",\"token\":\"eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUM" +
            "iLCJjcnYiOiJQLTI1NiIsIngiOiJpMjVJMk14cXZTbW9LTEN2azFVbVIzekY2TmprSGxONjhYVnRDWThCSjRBIiwieSI6Im81Zlp" +
            "JNDJSR09PUXZlV2RnMDgyLUFUU1hOajVDUDg0YTVtWHVmdTFuU3MiLCJkIjoiQVEifX0.Si511D4ROFiPK4N6Q9yVcfJtNjLPEm0" +
            "Kuhsv935jATKYQK4q2Zk7PA.PM1VYzJ765SmEVyv.HEl19Go.2q0M9Ml_fdAnIeVz8MkOpg\",\"key\":\"ec\",\"plaintext" +
            "\":null},{\"name\":\"epk with a coordinate that is a list\",\"token\":\"eyJhbGciOiJFQ0RILUVTK0EyNTZL" +
            "VyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOlsiS0cyMGxHV09VRFl0dEV3S3Iy" +
            "S2pRVlFPdUxlZU50N1JHckxDZnNwU05hSSJdLCJ5IjoiSXJWcTZ6RnJGel9oS1FwNVNPQU9jY21WV2FqLVRfSHd3alBCbURJQmZK" +
            "VSJ9fQ.e3MYiIysw10BCfnOg-K8yGSj9Bfqrg12zfjVpIeASQct0ovfk5FA-Q.OzDJo_BoS81gL0FL.Ows2f0o.3XezDFBvyLUCx" +
            "Ff8--g7Lg\",\"key\":\"ec\",\"plaintext\":null},{\"name\":\"epk that is not on the curve\",\"token\":" +
            "\"eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIn" +
            "giOiJrWUVDUFBPR0NFb1BxMXJ2aUl5TWthQzZzcnBoWFZiX1Z6LUdUVUNCSXI4IiwieSI6IkFRRUJBUUVCQVFFQkFRRUJBUUVCQV" +
            "FFQkFRRUJBUUVCQVFFQkFRRUJBUUUifX0.ocEwMFgtHT6sSwSIKvPNphyQdFFoocKqJeji56SuUFy0qS9incol0Q.ecIedGNkUAp" +
            "zQ2c9.iY3pOY8.hD8sVcqC7V82W3Hlg10_Fg\",\"key\":\"ec\",\"plaintext\":null},{\"name\":\"wrapped key ch" +
            "anged\",\"token\":\"eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJj" +
            "cnYiOiJQLTI1NiIsIngiOiJiakpTZGoxT3hvY0EtdUpJMHBCR0xqTEFoNXZrUFhNNk9vSW1WekhwRE1rIiwieSI6InhuNk0xRGpu" +
            "WHlnMkNIWmhBZjlRU0tOd0xDeHBWcDdvaGEwUGJkTEpLLUUifX0.ATexuOd9VABEbCqGsBREhwtcMYBsxYNME87hdAuAsGK3efRs" +
            "NkXDUA.B-GSY9uIGh_3NRkD.Jk6wygo.ZlPW0k6JcFxxTWSfO7ipdw\",\"key\":\"ec\",\"plaintext\":null},{\"name" +
            "\":\"apu that is a number\",\"token\":\"eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsi" +
            "Onsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiI0dGVEQk1udmVmcUY2ZHAxbkFlTjE0aWtpWnV0OUplcHYwZkkzSVc4YUJr" +
            "IiwieSI6IlhNOVc3NG9qbFhpWGVDUnRiRHZPZm1mVjBZVnJseGtSY2c1ZzAycmgxNUkifSwiYXB1IjoxfQ.9hwWwqLYSw9dAnkti" +
            "Zc0GEzCzcJkAAZK-7SP14ywTmkpIp2v0QILjA.PwNh2K0IUsv6_t1L.RAW83LE.a3SC4mwUOFqQq1M4fgoqfA\",\"key\":\"ec" +
            "\",\"plaintext\":null},{\"name\":\"apu that is not base64url\",\"token\":\"eyJhbGciOiJFQ0RILUVTK0EyN" +
            "TZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiJUYk9NVTJ3NmZ1cW1PYVdDZ" +
            "GNGNVJzM3A4NU5Fb21ZRW80ZmpteEdXSGxNIiwieSI6Ikdndnhya3prS0NSNWFUUk54a2t0UWRrU2M5QVhLbHh1c2t1RnFLcXU5e" +
            "FkifSwiYXB1IjoiISJ9.127ap0PI2Uo-R-bJsKS1b2T4y0fFXYHgSZH4vx9qjBcWRyHGhDoyJQ.-a4R9S4_Kh_KCzBl.ffaaSzQ." +
            "ymxtIrFDjBvpIou7KGJD3g\",\"key\":\"ec\",\"plaintext\":null}],\"privateKeyPem\":\"-----BEGIN PRIVATE " +
            "KEY-----\\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQDhsvRvmAqU/WfV\\nYAAUTL/IAxriV2B1qRbLSU" +
            "LfA7FQafWrOQo35/HZ1x5SGjZkEJE/4DO51pFBcvo2\\n++vBwbY2DZq4xerSjHiRivAJFWxg0dnp+VRTMzNMA2d2DQpepclv6Bl" +
            "uSHLOxep4\\n0Y/KOJcFQ9hQ8nq2oi0NQ20Z225P122DiX/SR6myhkp0tJgtf5ONRZl8FMTP2Bh0\\n0/KuK+S98O5H324CTWYuH" +
            "fF2tv9wDELeZY9YUnyiiSOstgOZ5MOOLOQspYY+rxf6\\nox9Ga9GtqhuDwCOxkmg9clyPzSYd6Qi6wSElnozF7nuiugDn8ZwMPn" +
            "90Wc3L9usC\\nK6FU4MmxAgMBAAECggEAFiP1AKF8oEL/lZn2SAeDZL6RO5TwvHoa51RHgBMfqNDM\\nLcDJtNRHEGSe79TscwKB" +
            "DTAUQu2+kBoUW6J47SfwlPreq7OWppLrHPPxOiLk39aW\\nNvKjiAnkxVcsJhN/aet/iD/PhtcKlCgsKS/9mAvXHMgcB0zSJupf2" +
            "wY7RKcW+jPr\\nt6RMLs2AKYox5rfop+vj9ImWtjqCVl9HsjD6Sj4982WRCvw+hHWXOeP91bXo537c\\nTG/8kCG2K2//USdmu+l" +
            "COFLPLAiRO9fY2eNsXz4bW85k5QLfEHzINNMxBCcc/Ekn\\nEuKAhqsThYifjGyP7ZUMB91a8daGasnmg/nqxSmwFQKBgQD3Gia5" +
            "7oSncKJtijWt\\nOFUXPLcfM4WI3QxPN06NRqnVJcYJQriSt7iLrKjLsHYAJ4gnxCv9BysBCU9xDPZJ\\nDrX8X1Y0xncv5vUi11" +
            "yljck2ToIZRFRyezoc/luxATDzItOovjduJs1U0Qk+KXCa\\nuE+pE1cZJnq7cGxcc9h64wzRVwKBgQDp04EfXDqCPGF542AphV7" +
            "kn/mVFtsblHBb\\njvcP0sLCjtRFAMzN9q1lGTOJLQnSlu4dHxJPN2FJ8AZ/40tM/NP79eU9SFOjN8my\\nzxX3AcPAr6Q3yfZXS" +
            "RDzD86QL/Qx48iWqEG6mBk+nzzhNb+R0pNFZv1ZCVzuY1VO\\nVPenp+ywNwKBgEypBFKyuNzpiLrLIhP3Yg6ve3Bmn4ryaRs6YV" +
            "hbD91ctq+wz2pV\\nLR/IFSX8PN+XZBpSNgNt8d2Ecez0xIOt2K/PNANzfw6RbIO+pLOH5WC/woTsOfa6\\nXDEaiH/FitYje97i" +
            "BHhb+V/S6jcqzBB0FeKyaVcYJQN5wWR9XC/juNpJAoGBANiK\\nOoXkT3rUmCDc5O0OyjZHwEbFh9wet37TAxHwSNUMmJ/egcwrq" +
            "aB6mjNrNjGD/LeT\\nUs1xp/NlCV/eCpodeeNYcRczp+D7hRrGlLzPMY18G0RfEHb8/2lZNh5pime5XsXG\\nxDgdKyPHLAYUVHi" +
            "i3ifjnLOb7CgIbbPBFCh7ZsI5AoGAHNFetSNcRzQ542aY6L5B\\n91IJnurhbNuF2E+t5jo4hBP2Ced4SSJAdqrZUZP1EO6xT0rV" +
            "32C4hw46wFeIQBmc\\nTXCtZ12XooRKOw1clnb1TzJZPC58+j3rW3Dxvq8qpaez4met0ZYSx4oYic9hg/8h\\nRn2g69lia6pzpn" +
            "8YKu87Ap8=\\n-----END PRIVATE KEY-----\\n\",\"ecPrivateKeyPem\":\"-----BEGIN PRIVATE KEY-----\\nMIGH" +
            "AgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgY4zq4VEmWxS40SUV\\ns4bwqu/MtxjflMDDcQkCGqFe0OChRANCAAT8R" +
            "6r+7EQA8mpYDrXxKteQU62Wo5ZD\\nfAnaJHexKVcwFK0VRDXti/s3aRfpBU3HO/wK6M9Qw0vGSWtIxsyNAp0a\\n-----END PR" +
            "IVATE KEY-----\\n\",\"weakPrivateKeyPem\":\"-----BEGIN PRIVATE KEY-----\\nMIICdgIBADANBgkqhkiG9w0BAQ" +
            "EFAASCAmAwggJcAgEAAoGBALh+UuP+F01yA5p7\\nnaTNShEqS40Ox7z1zO3j/3HKUYTI63C14+TaUI4E4bXf/8U85libpjXK+dV" +
            "Y1kfF\\nJvRYO7LJlL+2B/1mj86RUsFCcPKozCXqHnIk/2JNHI9KoQZ20y0/HK/A5hMFJjcs\\nbRRPdUkZSQLiG80f/l0Y6q7Pd" +
            "I09AgMBAAECgYBoT5QSMBGAyhvbdlT1XtSny+AX\\niunHnroVLrm43okkqGzltxF4zS6KfZwYNuPn4rziEG7zLyX+SFIvFfsmX9" +
            "SwFHQk\\nnJo1/HejeSR9sC0eSzIs1Hcoo1amPoBR6HnOxVsABJ98rpemoyQxkUn41JJ0c9pJ\\n38YoQNmA4oSNGIaFCQJBAO/L" +
            "jo6vQrVkf1G9NosCD5Dhim9YeSnOgT4UAFgVcgaR\\nJW2kJZrTVRw7EyGmu/NzT3LuKpo+FZacAhq9/k+5Rp8CQQDE9gz1xuS8C" +
            "9jd8t/e\\nx8JUXZH39iWtjeqZSgYQaD1L1gy9bMIKaG43xS3CbbtKSNpPKQUshUwnDzBPV+14\\nCaqjAkEAx1w+2xWOqmwxBe3" +
            "/aLZ/5n38r/GoWj+bZ9cNKi46LIeDzJHJydylR+E9\\nWJ7cZ9yYUv77YFz5acuuXDlVM0bgFQJAKNMXPJpNLu0FtntxC6w8C2CZ" +
            "sNvEU4Tm\\n6378Yso4ak+jtF+mmKGstsKYCYTVHUCcf2vxNpkqf64WRVvkTM00IQJAMRKUG6ky\\nTdJZwr+QrGVNiRKuQNJqqC" +
            "9Vw7kIrNy6xxSw6aWlnQNKcafM2W+LnUybZmG4jrYp\\nTtIaRPtsOIoq4g==\\n-----END PRIVATE KEY-----\\n\"}";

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
            var key = keys(Map.of("keys", List.of(c.get("jwk"))));
            assertThrows(ZitadelAuthException.class,
                    () -> jwt.verify(Json.text(c.get("token")), id -> key, expected), Json.text(c.get("name")));
        }
    }

    @Test
    void jWECases() {
        Map<String, Object> file = Json.object(JWE);
        for (var one : Json.list(file.get("cases"))) {
            Map<String, Object> c = Json.map(one);
            String token = Json.text(c.get("token"));
            boolean curve = "ec".equals(c.get("key"));
            String pem = Json.text(file.get(curve ? "ecPrivateKeyPem" : "privateKeyPem"));
            String plain = Json.text(c.get("plaintext"));
            if (plain == null) {
                assertThrows(ZitadelAuthException.class,
                        () -> new ZitadelPemDecrypter(pem, curve ? "ECDH-ES+A256KW" : "RSA-OAEP-256").decrypt(token), Json.text(c.get("name")));
            } else {
                assertEquals(plain, new ZitadelPemDecrypter(pem, curve ? "ECDH-ES+A256KW" : "RSA-OAEP-256").decrypt(token),
                        Json.text(c.get("name")));
            }
        }
        assertThrows(ZitadelAuthException.class,
                () -> new ZitadelPemDecrypter(Json.text(file.get("weakPrivateKeyPem"))));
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
        var weak = Json.text(Json.object(JWE).get("weakPrivateKeyPem"));
        for (var key : List.of(weak, pemOf("Ed25519", null), pemOf("EC", "secp384r1"), "x")) {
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
}
