package com.zitadel.auth.testkit;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertThrows;

import com.zitadel.auth.internal.Json;
import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.authorize.ZitadelAssuranceStep;
import com.zitadel.auth.authorize.ZitadelIssuerStep;
import com.zitadel.auth.authorize.ZitadelPkceStep;
import com.zitadel.auth.authorize.ZitadelResourceStep;
import com.zitadel.auth.authorize.ZitadelStateStep;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.config.ZitadelLifetime;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelPublicCredential;
import com.zitadel.auth.credential.ZitadelRefreshToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.credential.ZitadelSecretCredential;
import com.zitadel.auth.dialect.ZitadelExpectation;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.dialect.ZitadelV5Dialect;
import com.zitadel.auth.grant.ZitadelAssertionGrant;
import com.zitadel.auth.grant.ZitadelCodeGrant;
import com.zitadel.auth.grant.ZitadelRefreshGrant;
import com.zitadel.auth.grant.ZitadelServiceGrant;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.jose.ZitadelPemDecrypter;
import com.zitadel.auth.jose.ZitadelPemSigner;
import com.zitadel.auth.permission.ZitadelObjectRef;
import com.zitadel.auth.permission.ZitadelQuestion;
import com.zitadel.auth.permission.ZitadelRoleDecider;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.port.ZitadelMemoryLocker;
import com.zitadel.auth.proof.ZitadelHttpSignatureChecker;
import com.zitadel.auth.proof.ZitadelHttpSignatureSender;
import com.zitadel.auth.session.ZitadelCookieSession;
import com.zitadel.auth.session.ZitadelMemoryStore;
import com.zitadel.auth.session.ZitadelStoredSession;
import java.util.List;
import java.util.Map;
import java.util.stream.Stream;
import org.junit.jupiter.api.Named;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.function.Executable;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.MethodSource;

class ContractsTest {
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

    private static final ZitadelFixedClock CLOCK = new ZitadelFixedClock(1_800_000_000L);
    private static final ZitadelFakeIssuer ISSUER = new ZitadelFakeIssuer("https://issuer.example.com", CLOCK);
    private static final ZitadelAuth AUTH = new ZitadelAuth(config(),
            ZitadelAuthOptions.builder().http(ISSUER).clock(CLOCK).build());
    private static final ZitadelSecret SECRET = ZitadelSecret.of("s".repeat(32));
    private static final ZitadelPemSigner SIGNER = com.zitadel.auth.TestKeys.signer();

    private static ZitadelAuthConfig config() {
        return ZitadelAuthConfig.builder().issuer("https://issuer.example.com").clientId("app")
                .redirectUrl("https://app.example.com/auth/callback").secrets(ZitadelFakeUser.TEST_SECRET)
                .lifetime(3600, 86_400).build();
    }

    private static Named<Executable> of(String name, Executable run) {
        return Named.of(name, run);
    }

    static Stream<Named<Executable>> applicationContracts() {
        var user = new ZitadelExpectation(AUTH.config().issuer(),
                List.of(com.zitadel.auth.identifier.ZitadelAudience.of("app")), null);
        return Stream.of(
                of("tokenSource", () -> ZitadelTokenSourceContract.verify(AUTH.tokens().service())),
                of("loginHook", () -> ZitadelLoginHookContract.verify(session -> session,
                        ZitadelFakeUser.session(CLOCK).build())),
                of("logoutReceiver", () -> ZitadelLogoutReceiverContract.verify(new ZitadelAuth(config(),
                        ZitadelAuthOptions.builder().http(ISSUER)
                                .sessionSource(new ZitadelStoredSession(new ZitadelMemoryStore(),
                                        new ZitadelSealer(List.of(SECRET)), new ZitadelLifetime(3600, 86_400),
                                        CLOCK, true))
                                .build()).logout().backChannel())),
                of("tokenVerifier", () -> ZitadelTokenVerifierContract.verify(AUTH.tokenVerifier(),
                        ZitadelAccessToken.of(ISSUER.sign(Map.of("aud", "app"))), user)),
                of("guard", () -> ZitadelGuardContract.verify(AUTH.guards().login())),
                of("dialectV4", () -> ZitadelDialectContract.verify(new ZitadelV4Dialect())),
                of("dialectV5", () -> ZitadelDialectContract.verify(new ZitadelV5Dialect())));
    }

    @ParameterizedTest
    @MethodSource
    void applicationContracts(Executable contract) {
        assertDoesNotThrow(contract);
    }

    static Stream<Named<Executable>> credentialAndGrantContracts() {
        var client = ZitadelClientId.of("c");
        return Stream.of(
                of("publicCredential",
                        () -> ZitadelCredentialContract.verify(new ZitadelPublicCredential(client))),
                of("secretCredential",
                        () -> ZitadelCredentialContract.verify(new ZitadelSecretCredential(client, SECRET))),
                of("serviceGrant", () -> ZitadelGrantContract.verify(new ZitadelServiceGrant())),
                of("codeGrant", () -> ZitadelGrantContract
                        .verify(new ZitadelCodeGrant("c", "v", "https://app.example.com/cb", List.of()))),
                of("refreshGrant", () -> ZitadelGrantContract
                        .verify(new ZitadelRefreshGrant(ZitadelRefreshToken.of("r")))),
                of("assertionGrant", () -> ZitadelGrantContract
                        .verify(new ZitadelAssertionGrant(SIGNER, "u", "https://id.example.com", List.of(),
                                CLOCK))));
    }

    @ParameterizedTest
    @MethodSource
    void credentialAndGrantContracts(Executable contract) {
        assertDoesNotThrow(contract);
    }

    @Test
    void deciderContract() {
        var principal = AUTH.dialect().principal(new ZitadelClaims(Map.of("sub", "a")));
        var question = new ZitadelQuestion(principal, com.zitadel.auth.identifier.ZitadelRole.of("r"),
                (ZitadelObjectRef) null, null);
        ZitadelDeciderContract.verify(new ZitadelRoleDecider(), List.of(question));
    }

    static Stream<Named<Executable>> keyContracts() {
        var jwe = Json.object(JWE);
        String token = Json.text(Json.map(Json.list(jwe.get("cases")).get(0)).get("token"));
        return Stream.of(
                of("signer", () -> ZitadelSignerContract.verify(SIGNER)),
                of("decrypter", () -> ZitadelDecrypterContract.verify(
                        new ZitadelPemDecrypter(Json.text(jwe.get("privateKeyPem"))), token, "hello")));
    }

    @ParameterizedTest
    @MethodSource
    void keyContracts(Executable contract) {
        assertDoesNotThrow(contract);
    }

    static Stream<Named<Executable>> portContracts() {
        return Stream.of(
                of("cache", () -> ZitadelCacheContract.verify(new ZitadelMemoryCache())),
                of("locker", () -> ZitadelLockerContract.verify(new ZitadelMemoryLocker())),
                of("clock", () -> ZitadelClockContract.verify(com.zitadel.auth.port.ZitadelClock.SYSTEM)),
                of("a broken guard fails", () -> assertThrows(AssertionError.class,
                        () -> ZitadelGuardContract.verify((request, context) -> com.zitadel.auth.guard.ZitadelProceed
                                .anonymous()))));
    }

    @ParameterizedTest
    @MethodSource
    void portContracts(Executable contract) {
        assertDoesNotThrow(contract);
    }

    static Stream<Named<Executable>> proofAndStepContracts() {
        var sender = new ZitadelHttpSignatureSender(SIGNER);
        var request = ZitadelHttpRequest.of("POST", "https://api.example.com/").withBody("{}");
        return Stream.of(
                of("proofSender", () -> ZitadelProofSenderContract.verify(sender)),
                of("proofChecker", () -> ZitadelProofCheckerContract.verify(
                        new ZitadelHttpSignatureChecker(List.of(SIGNER.publicKey())),
                        new ZitadelClaims(Map.of()), () -> sender.prove(request, null, null))),
                of("stateStep", () -> ZitadelAuthorizeStepContract
                        .verify(new ZitadelStateStep(com.zitadel.auth.port.ZitadelRandom.secure()))),
                of("pkceStep", () -> ZitadelAuthorizeStepContract
                        .verify(new ZitadelPkceStep(com.zitadel.auth.port.ZitadelRandom.secure()))),
                of("issuerStep", () -> ZitadelAuthorizeStepContract.verify(new ZitadelIssuerStep())),
                of("resourceStep", () -> ZitadelAuthorizeStepContract.verify(new ZitadelResourceStep(
                        List.of(com.zitadel.auth.identifier.ZitadelResourceUrl.of("https://api.example.com"))))),
                of("assuranceStep", () -> ZitadelAuthorizeStepContract.verify(new ZitadelAssuranceStep(
                        new ZitadelAssurance(false, null, null), List.of("mfa")))));
    }

    @ParameterizedTest
    @MethodSource
    void proofAndStepContracts(Executable contract) {
        assertDoesNotThrow(contract);
    }

    static Stream<Named<Executable>> sessionContracts() {
        return Stream.of(
                of("cookieSession", () -> ZitadelUserSessionSourceContract.verify(new ZitadelCookieSession(
                        new ZitadelSealer(List.of(SECRET)), new ZitadelLifetime(3600, 86_400), CLOCK, true))),
                of("sessionStore", () -> ZitadelUserSessionStoreContract.verify(new ZitadelMemoryStore())),
                of("sessionIndex", () -> ZitadelSessionIndexContract.verify(new ZitadelMemoryStore())),
                of("tokenStore", () -> ZitadelTokenStoreContract
                        .verify(new com.zitadel.auth.client.ZitadelMemoryTokenStore())));
    }

    @ParameterizedTest
    @MethodSource
    void sessionContracts(Executable contract) {
        assertDoesNotThrow(contract);
    }
}
