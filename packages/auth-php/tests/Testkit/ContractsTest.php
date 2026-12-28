<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Testkit;

use Nyholm\Psr7\Factory\Psr17Factory;
use Nyholm\Psr7\Request;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestWith;
use PHPUnit\Framework\TestCase;
use Psr\Clock\ClockInterface;
use Psr\Http\Message\RequestInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Authorize\ZitadelAssurance;
use Zitadel\Auth\Authorize\ZitadelAssuranceStep;
use Zitadel\Auth\Authorize\ZitadelAuthorizeStepInterface;
use Zitadel\Auth\Authorize\ZitadelIssuerStep;
use Zitadel\Auth\Authorize\ZitadelPkceStep;
use Zitadel\Auth\Authorize\ZitadelResourceStep;
use Zitadel\Auth\Authorize\ZitadelStateStep;
use Zitadel\Auth\Client\ZitadelFixedRegistration;
use Zitadel\Auth\Client\ZitadelMemoryTokenStore;
use Zitadel\Auth\Client\ZitadelRegistrationInterface;
use Zitadel\Auth\Client\ZitadelTokenStoreInterface;
use Zitadel\Auth\Config\ZitadelAuthConfig;
use Zitadel\Auth\Config\ZitadelLifetime;
use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelCredentialInterface;
use Zitadel\Auth\Credential\ZitadelPublicCredential;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelSealer;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Credential\ZitadelSecretCredential;
use Zitadel\Auth\Dialect\ZitadelDialectInterface;
use Zitadel\Auth\Dialect\ZitadelExpectation;
use Zitadel\Auth\Dialect\ZitadelPrincipal;
use Zitadel\Auth\Dialect\ZitadelPrincipalKind;
use Zitadel\Auth\Dialect\ZitadelTokenVerifierInterface;
use Zitadel\Auth\Dialect\ZitadelV4Dialect;
use Zitadel\Auth\Dialect\ZitadelV5Dialect;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Grant\ZitadelAssertionGrant;
use Zitadel\Auth\Grant\ZitadelCodeGrant;
use Zitadel\Auth\Grant\ZitadelGrantInterface;
use Zitadel\Auth\Grant\ZitadelRefreshGrant;
use Zitadel\Auth\Grant\ZitadelServiceGrant;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Guard\ZitadelGuardInterface;
use Zitadel\Auth\Guard\ZitadelLoginGuard;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelRole;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Internal\RefuseAll;
use Zitadel\Auth\Internal\SystemClock;
use Zitadel\Auth\Jose\ZitadelAlgorithmInterface;
use Zitadel\Auth\Jose\ZitadelClaims;
use Zitadel\Auth\Jose\ZitadelDecrypterInterface;
use Zitadel\Auth\Jose\ZitadelPemDecrypter;
use Zitadel\Auth\Jose\ZitadelPemSigner;
use Zitadel\Auth\Jose\ZitadelSignerInterface;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Login\ZitadelLoginHookInterface;
use Zitadel\Auth\Logout\ZitadelLogoutReceiverInterface;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelQuestion;
use Zitadel\Auth\Permission\ZitadelRoleDecider;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Port\ZitadelLockerInterface;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Proof\ZitadelHttpSignatureChecker;
use Zitadel\Auth\Proof\ZitadelHttpSignatureSender;
use Zitadel\Auth\Proof\ZitadelProofCheckerInterface;
use Zitadel\Auth\Proof\ZitadelProofSenderInterface;
use Zitadel\Auth\Proof\ZitadelReplayGuard;
use Zitadel\Auth\Session\ZitadelCookieSession;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelSessionIndexInterface;
use Zitadel\Auth\Session\ZitadelSessions;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Session\ZitadelUserSession;
use Zitadel\Auth\Session\ZitadelUserSessionSourceInterface;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;
use Zitadel\Auth\Testkit\ZitadelAlgorithmContract;
use Zitadel\Auth\Testkit\ZitadelAuthorizeStepContract;
use Zitadel\Auth\Testkit\ZitadelCacheContract;
use Zitadel\Auth\Testkit\ZitadelClockContract;
use Zitadel\Auth\Testkit\ZitadelCredentialContract;
use Zitadel\Auth\Testkit\ZitadelDeciderContract;
use Zitadel\Auth\Testkit\ZitadelDecrypterContract;
use Zitadel\Auth\Testkit\ZitadelDialectContract;
use Zitadel\Auth\Testkit\ZitadelFakeIssuer;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelGrantContract;
use Zitadel\Auth\Testkit\ZitadelGuardContract;
use Zitadel\Auth\Testkit\ZitadelLockerContract;
use Zitadel\Auth\Testkit\ZitadelLoginHookContract;
use Zitadel\Auth\Testkit\ZitadelLogoutReceiverContract;
use Zitadel\Auth\Testkit\ZitadelProofCheckerContract;
use Zitadel\Auth\Testkit\ZitadelProofSenderContract;
use Zitadel\Auth\Testkit\ZitadelRegistrationContract;
use Zitadel\Auth\Testkit\ZitadelSessionIndexContract;
use Zitadel\Auth\Testkit\ZitadelSignerContract;
use Zitadel\Auth\Testkit\ZitadelTokenSourceContract;
use Zitadel\Auth\Testkit\ZitadelTokenStoreContract;
use Zitadel\Auth\Testkit\ZitadelTokenVerifierContract;
use Zitadel\Auth\Testkit\ZitadelUserSessionSourceContract;
use Zitadel\Auth\Testkit\ZitadelUserSessionStoreContract;
use Zitadel\Auth\Token\ZitadelTokenSourceInterface;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class ContractsTest extends TestCase
{
    private const array JWE = [
        'cases' => [
            [
                'name' => 'RSA-OAEP-256 with A256GCM',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.lNWKiho2zRMLOY7SpItfwKMpCv__2hVgbCUDYiPW-29M_aYNhSt9G67oLkmOK49_Ieg0UM0dQOkDT1KbHLE76sRR01gpdevySY-Hp9G_XRhCLIbBsvBWDy1ude8K-IOhgX3EAuvmi5GtjJkMkI48U4fGEfyljjKVdtYsu80PMpR2Z1KzMgYHBrG9QUTqxonSv6u3eUGASjxnCW0ibXTn-IAf_9DM6_wStG1k1z3l-oIfoz1Fi4SzsxHoPnv9nkFlIr2llCFLFDYqgl9G1n-_xUkF1MwnCfng4oDenqm5QBVhH68CL89K34RbNE7p2R14xH7aIUi1gGNc8gGBLaqFUQ.hlwyyiApf4dO4vSQ.DakDlCE.6WI-Z0YP15eP72Ya_YbDtA',
                'plaintext' => 'hello',
            ],
            [
                'name' => 'RSA-OAEP-256 with A128CBC-HS256',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMTI4Q0JDLUhTMjU2In0.XSsbf__dvzJGZX14Cy4lsLVCr_IHzBTh1C6VT3t6hnX_47P2tb0q2JngBvNEqgsxLcFGyv6YemR4FfC5mLIyY3pnuRmzhaJ0UGYvu5D8iGdZDX8pBYkWgxJwA0YE0v1iGcKZBjkPtcdDJIjoo9PzXRfKPhSZzu-ptMB1nPUtppiO1S1zzNJ7ZBWk9S5m303wDurBLUB1A82WRgsip_4e5lM6cHwEf_7pARHYHFJBzmzEPmEhcAdmaooV1-Wh8TYFLLiOF1IReiVoHG3gmhVuWuNrZkLn_IZXxAIb5_giYmcM0YH-46WqTaVq8H9_rxMkG7cLDS1alXMMr1iM7FO41A.MR6crpHmnFWhSt5M0WInsQ.2S-j2sLBSvqNMK_7udxFAQ.2jq2X2sj_6kP4nV9uL-7QQ',
                'plaintext' => null,
            ],
            [
                'name' => 'changed',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.lNWKiho2zRMLOY7SpItfwKMpCv__2hVgbCUDYiPW-29M_aYNhSt9G67oLkmOK49_Ieg0UM0dQOkDT1KbHLE76sRR01gpdevySY-Hp9G_XRhCLIbBsvBWDy1ude8K-IOhgX3EAuvmi5GtjJkMkI48U4fGEfyljjKVdtYsu80PMpR2Z1KzMgYHBrG9QUTqxonSv6u3eUGASjxnCW0ibXTn-IAf_9DM6_wStG1k1z3l-oIfoz1Fi4SzsxHoPnv9nkFlIr2llCFLFDYqgl9G1n-_xUkF1MwnCfng4oDenqm5QBVhH68CL89K34RbNE7p2R14xH7aIUi1gGNc8gGBLaqFUQ.hlwyyiApf4dO4vSQ.DakDlCE.6WI-Z0YP15eP72Ya_YAAAA',
                'plaintext' => null,
            ],
            [
                'name' => 'RSA1_5',
                'token' => 'eyJhbGciOiJSU0ExXzUiLCJlbmMiOiJBMjU2R0NNIn0.oSzRwxjnm7UNw2i2x_Pp9jf6OffHSODfXjN2AICZJQoYKk-JWjo3GC-WiJ4YIQTHTNo9rFn6AyeDTph1ia07ACj0RI6Va_iLFq8L0ZYucxldKJpzm88Os1cAyxaI9WonehlJvPLlh5JPNaTBhSQ2RTScmJU5paTH50hk1O0WfcsT79v-MOwc3-6htUvkxV9IWZ-SvN9ned2p2WPhjJQ6dbcrQAG4UwuJ8P8L7SUt5oenRdxSLUtYLXfd24dCxao4vzIiFqc1ezDZKRSDPNKBGkIR_c2msMxU-GDBZdlaG1Lx2TKDgYqnQGYtEV-BeKZV4a54a4q2yzCgzxHnbczxUQ.OnjuTllcOCjWGncM.mVVlRK4.P49meSu4hYS99mkdV5Otjw',
                'plaintext' => null,
            ],
            [
                'name' => 'not encrypted',
                'token' => 'a.b.c',
                'plaintext' => null,
            ],
            [
                'name' => 'ECDH-ES+A256KW with A256GCM',
                'key' => 'ec',
                'token' => 'eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiI2czliRXotVTFOT0pSRUZfekx3Tnk3cExFWkZnNXNmVlJHc3NIVlN2TGpvIiwieSI6InpPaFhBcEtaN3N0Q0FtWlVlYnVmWEdZRXNsZ0Z5WmFSbXMzaEtLelFsRFEifX0.294L1YwGWMjaQMKIyYpmfT2kqkPlZcq9cZRXubGiWAoz1stzMHcSSw.AkFiC6mQIfd7GpLM.ea8SCE4.xaZKg47d0_fnqLycliMs5g',
                'plaintext' => 'hello',
            ],
            [
                'name' => 'ECDH-ES without key wrap',
                'key' => 'ec',
                'token' => 'eyJhbGciOiJFQ0RILUVTIiwiZW5jIjoiQTI1NkdDTSIsImVwayI6eyJrdHkiOiJFQyIsImNydiI6IlAtMjU2IiwieCI6Inh0VHZaM1QzZnJadDNEVGo4QndpMUxVczJGTjVpU1pMT2tiSUk2MVpCUkUiLCJ5IjoiQ2dzQVNXc2t5XzlfY0stZUpieEZjR3VjRXR4b25WaGtQMWtObzFjX05DNCJ9fQ..5-iJhvN_BsfuIxRV.ZtvQtgE.d2_eh1_1QpWL5oQhiaykpw',
                'plaintext' => null,
            ],
            [
                'name' => 'ECDH-ES+A256KW with A128GCM',
                'key' => 'ec',
                'token' => 'eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkExMjhHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiJ4YnFaZXdLWDAzNklhZlh6SVBSQmlMcU1sTnlXa0ZMQWNza0xIWmVoWFhZIiwieSI6InRiRF9qOHpCTFJzYzR3bWxDM2M4Y0ZFejl1M0U5VlhraUd2VGdvWjcxeXcifX0.9Sfjo6_u31aX1p0ofP9sExh9d93QtAlw.IOUPa3hnRTUNJCtM.rlqe-e0.KdHv2U9xwwxU35bN9Wz62g',
                'plaintext' => null,
            ],
            [
                'name' => 'apu and apv',
                'token' => 'eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiI2OVoxU0hVMEdXbEFZdEVrY3VMRXZCRWZia2tOOWdwaU5iRWlXbEdrUzJBIiwieSI6Ik5zUklrYkswN3VSaDdtSTRSS3ZlLTB5N2N1ZFl4VnMzTW1fODc2b0ktc0kifSwiYXB1IjoiYzJWdVpHVnkiLCJhcHYiOiJjbVZqWldsMlpYSSJ9.-w0b_VoBI-d_T9Cr_WQdEuKDI6WCt8yOnM6jDx0OU3yaiNKGSzIVOw.73kTh1yBFcJe2k4E.yBGFh7I.d2ODFTcqaAXIXarqbA-KHA',
                'key' => 'ec',
                'plaintext' => 'hello',
            ],
            [
                'name' => 'white space around the token',
                'token' => "\n eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.HwmDfYYNuTH3bAyx1wpk6GpA6xoSrxQJYytUol6MOYCL8xXjgizbTcpENjsmkOaJ8KD3Q2nnM8VQhSe_HsMiBJIwnsqeSQN2aoMxEO_ckQfyQcirYhV-tUaoOMXg2pbCfBN3n32vPCOh2GZio48N2KF99Y6pN3O_lbDhVp-5eV8tCg0iCysI04bh9aqSvoD9mRGcEhdNBeXJGwejN0kyaz6iqHxylj30HP40SamzHtIT2KtBEGV82PRCjM6j-HZochZypIVDRWGbIpj-E1vyI66f9hHw97CHMxWlw0Z5q2TYNIp9J0Z6C6S3cbGEeF2xZge75Z8mIIsYbBIqoeL-OQ.dokcqlZ-Psxedngk.HJUEnM4.XTO8mC7IWm9tkO-oSGL0qw \r\n",
                'plaintext' => 'hello',
            ],
            [
                'name' => 'crit that is null',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIiwiY3JpdCI6bnVsbH0.tImiGm7DHwbdt_kdCRqNPi0vvjoHDv-P2qD3N-zgM79rUZATjckAqnFjPOVRfXyMp9UnuMl--GZkgfaUwjLm19ykYjBdz5izffspz9S7it6yeovxCQhcft24wqK3HF_tWnZOGRvAYRC28hzDtyGHxd4FmkYiylb2RcURMORoejUtlGSsLIF3XBV2DyJlCPBgrX9vLrk6-iWzlYuqoZI4J70uqixGib8iexlnDRL4TFWQbZ1-kwsunI9L9it0Ph7MjLANhChd8CW5UJOX9RVcJwF61sZRjL_f51vQ-gK6B7TXCWF0fqjM62h5bwVUdO-Y1JcNSopUxrZt7TIT0SlMFw.-sNh8j5BNRPBTiTM.YpNCCUU.bmFzOKPXqwn3g7F-usWv5w',
                'plaintext' => null,
            ],
            [
                'name' => 'crit that names a header',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIiwiY3JpdCI6WyJ4Il0sIngiOjF9.TdjrhUjHjCLmNNeUzFxhVl9x_bFPzeeym0gd84Yw-0a-inG8Lgqd5XKNsJvA0sji-4VV_fXx1d99JaNMV6hmjy4lDM-5bXKlIF36VM7KLinsIMr5szsDAsjPXSntApf_rex4pASRSUguct1b7Wgk7UbNRE394ozCjagAEQX68FOcsGu2M2CZXPi8bVxMy2NX30PkoRfIeC-_3Zg4yTmblvial5jfvKqVXkgYWwLRRao2x1mHfP9iPo2PUMyUb6bp8egE02C1MpnrjrJ6iPR5tYqUTrQEWTioCxNiiF5btkKx3GNQ5XxqUBMowleECcaRgDrp4SY7vdAlzwSFdQ2crg.Xq7tgE2Via72l_e9.WAK_yOU.ros4cKKMO8rOPK0M94PmqA',
                'plaintext' => null,
            ],
            [
                'name' => 'zip',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIiwiemlwIjoiREVGIn0.PCyWOwkhqoBZA0rip-7NhdcM1e_qlWD8QwJXbRBiq5IOBDSv3KLzLeONu3mE50pAJqZfE-ifXrBYCKUMzkEFgjplbWw9uPZ_7bk0-IgTxRVaLCkSef18mSyxjUx3SDgFWH1BFUtWFVUv7MfTwjx97MUCxtcSN8e_psAtrCOzBCNNX9sG_WmrO1dnQAz-mguLw4K94J3TxwxP6dwyfmW2v5qseVouKEIPe08GmJmtpOVTMgG3RAF-QEaaH8fGNR3ZhotmIEUXpb4vBEPOy0kXNzjdaz3SYwU_blcbNxW0oCnFaFX3muUzWaaw8OJKDYt9EjUbpMrDkl3Rq6mshZbJbQ.XAjsNo6llXb2m86k.iHKxjdI.qKII36OtLDxSkx6EmPY3MA',
                'plaintext' => null,
            ],
            [
                'name' => 'zip that is null',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIiwiemlwIjpudWxsfQ.ZvSXXnlCO228wwhiWZO4JHIiiKHCghDfXTW-ZfWFniXYhZpPyir5PelaDvUTbwhHp5DybqclY4DwD6wSGlYPMwSz5wxFfxPE91UsA9wnXZXmGm9UBADCAVm2U-ce9iaWTnA2rlCw0grXzY2ham8TaXPZBV1CBnZrHmFCTbpNJ6jopiS-xQmImVJeRzoIxd7BeajBHvhrVsM6Sve6_B4orvG5XaokgjEu12V_0i3JbTVKbkPSA51SJAkQJkoSuy-UQzilDcEwFBzVZOz0RlRj1ALIUUBqyWkiPc7W-S56IzlPbOlB8JaNw8F4h33XLtnotnQZZKEAoMgEj1orPBRy8A.6dJOLoQhL_ibmh5v.2kPDO3I.AgONRzx4V140i_hktPjSBA',
                'plaintext' => null,
            ],
            [
                'name' => 'tag of 12 bytes',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.B2k7v8E1Lmu3wlJHO7EMqQRK3fyv8CnZDo2NopVHKc-GQItee8bSGV-LZuJKtp3DhdAIu3C1tKIwVlgD6CP1EgQwO6eWc7jDwRFPwFDp0vR1aURVwvQBkU2MfWRTyyZCSnvRpXbfoYcQWpC_eo_o1752a-cfuN75TpffnjNZ9ugpSK87Lq7miorAqcsKqXdy82svz0qa8PcOYzUJtkpr7WJH65LWXGDWxqCRDOCnYpNChjDdR0YHQpWbbQwPDdJwHs0vI0sn7gzgSiBiDY-tPYm7l6mqnZDjm7YcjRunA_ZmjyYcqcRnMziUWtkqC5TiTYkipE9WqQncSwLsbXph4A.EDUym0TblaFpKzOu.MXbTvWg.TqtUBYVnbjQn0fs4',
                'plaintext' => null,
            ],
            [
                'name' => 'initial value of 16 bytes',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.oBfpAWd7OabrDkhpN4D5p_AZRmGTUsJ2X1dXX7jHR97J5-8zk13g_CFZhVVB1b1ivuk0hKzs3xdnv0fc76XkWdr4ZmQfzIXUOQs90WZXVqKAAy_2Xl17ttqv49VqYb-uGky2ixEc4l-bPYmB1x_6XwRFxz8QJaqMAizsbkDjZ4KcV-LIvbfw85_Cc-Jz5rnEZqJsH8jI-hQYd0ho746959x66FV8kaSopVDXskWNzvsugLW9hzYEFRePnkdApdK5ZMu5J87JgntnGhoeaKLhBfEfzULbrQtGwvYPvhEn5QVc83QWB7iA3TjFSWMUDZlAwKpGvVvEmEqBdsDkzRvYqg.Ukv5QUOSq9oZw_XivvykhA.OafKOXo.QKSjXD6TQ8nAGtTZLdhRBg',
                'plaintext' => null,
            ],
            [
                'name' => 'content key of 16 bytes',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.Eo97ILvKwZyzwSJBUE2QHuHdyFVp5S3auaDx2CoJFlACfvDcI8fgJa5b1GVuJVXlMT9fH60gVT0HoYpWrUb1TQ2LbadFNZvdcrsHy1S_6aDTPo1eEg0Vn33SLCQIGsIKtdXZcoOOR3o7QS7xpY2w6kVRewUVYMM4QiBN3rubB0_jhbSNoz7wRwBNMZG1J2coEyAQ9qvrlZjU0TOscILWNJlgc6D82MOS5svvqEk44mbeeAs8nPkKC4StCOMAuyMCxcjnj1ebFvkHSjIHVUg9prWCRJhhtpPxOp5t3uyZ-Cvb8EUG91jvJWxEdk_YGyKbSBCXspUOgnKJsC6wLPhqTA.AaAANc384bMyL-4X.yTDayqM.hAy4tmpwKMjwlQpnE-64CQ',
                'plaintext' => null,
            ],
            [
                'name' => 'alg in lower case',
                'token' => 'eyJhbGciOiJyc2Etb2FlcC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.0m4YxAYpIIjD3B9PlOXofZoDZtX2PFX_7bJvzKc52U-3gsA5Kz0Bc5807qwNOP1p7v5svaLL2r-QBdYaYuyRf_YvsGysoTR1PL1Bvjj03j43Pcd4jH9osNoyUOHCSjf6KNom2g7yruEBxkGiACfrFajeQTMPYS6i8Qp3jDraTYABjHg30W2-05-k2dsj_DUh5jvUA-knBTSlljtXvUc8Z-AVjORwc1_JXgGcoXTad5CaEWDi4yMQZ9Fr-B_fQSzkHL3AdE9Vxbsi-H0OfruAzmgirmnZ1jTIUEKy89JOdhQhnJZVObCAt-FosXTt6m5NuW0TQ3TRMPNCDA8rgjYpZw.Omjp7WkNNcBCUD1O.9CnpYpM.-JjRMekkuyTzVYWGwKjKow',
                'plaintext' => null,
            ],
            [
                'name' => 'enc in upper case',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJFTkMiOiJBMjU2R0NNIn0.sZDLIJ6LxtjZXmDgpB7qTJe0DZaQTcZ9aE3MCbQb2ENreWTqx05OW7Y88-YiKMdhHbhZMtfyHS__iD07cHSlNiIoOBnAds6mjw1sV8aYFp2G5Ds0FoqLdi3tPFXzSMyxw-ftGec5U22mcNtlbNobzCtaO8Yyjgk4dTllHm7LQeIhrJNJs9Ip98OhxpFBTKMo-BLr-jrD_PeBBsndFo-yH68k_bCIY7N9KUpvkVnZ9Zg3xYekKCDJ6UX9cM-0vBqYSjI2KovWMHfxKKnoCEYb4hifJ3iBAi7RMTUk_rcNBtHPkM1n5xTNMpXWdhzpr6nfmO44abtncG_eUCBrRoi28g._UwVhBOttaI1A-8s.P-iXdzU.x2GErtaMvqye5a3GSooejw',
                'plaintext' => null,
            ],
            [
                'name' => 'four parts',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.b9bJw6tea_AT2TrUNL-jmeJliRQdd9l_cVsMjdb-ml1VW4s1Ky--SkWWpjAdd0pNTPGpt1FUeKDmN7O2p-mNXQtllcvEcIh0v3XQAXWe1vzqt3dOdOaaRmg5GjIcqtubxmhgjaILHkchIqPMnxG7KPWcDUMUFBRlRYmk7tNe5ssc7SRZFkAEPbAoUcqOZXBP0qXLZIuECJ3Zp0BNwZ2AypM7ywyu4vBldzM3XqZMLbwszVHmy0ZtOVhJ9UL2HaNh446fmqUsM7Fzw-VZs-3z065Zgz-rOylYdKXfnveuOM_O0sLbqRORqsmAudtwvLQIrfYOK49jEgHbSvSpaZ4i2g.0xZaLzOEHQjlmdrj.fpkti2Y',
                'plaintext' => null,
            ],
            [
                'name' => 'six parts',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.oP6qkUW6Lrq5aQAbLayrZGgYBEQBQ43n7kZBsP8FAjK6TjLrEFUAvrTa2XmK846oLmu2w_TcaKEpzxqNuNx1tR8MUVUbBDwysu2YgnxndFUhcCYRYvVi8eHzF_yGR9ETCvt_da0yQ9H-Z3GDtzekBgU0l488At1CV9eVyUtpCCAenhqIyS_YH1PDQ1KGxHn9qt2f09i52jTM0qoSgqlb-wAg_RFHdg4yw4Uv31ruUAbLcIsvjtu5h_S5j7MuRJdtGzeq0qV0v9rJ4OErBAmX0RjdTnBXM8Cj_hvYJy71-ibrjzZBTDo7dqVZzf6mau5ydZ5d1u4FRsTJ9naPEGT0wQ.MTNiAhDqx31j4Y6u.8mIox0Q.bFWyATC8P3uyYyzGxP1qnw.AAAA',
                'plaintext' => null,
            ],
            [
                'name' => 'header that is a list',
                'token' => 'W10.27KPwVMxDUWNi3YjV8SD35q2HqD6UFDHN4meIMAFMDfAltYwWJ7VcyJVa9SY56uTQ6ngUBh3jysZbBPsjrfioVbXvD5IX2NUtmiPolXYcHxatM70nUYPhf9bMpcE_ZO4xTsqKH-Fgltb1C6Ye-G6p2QgwhY-8jtvqgnVvmSFR5zeRe0cv4DLqLxhKgMajVCrchwGvenUJhYQal-OT0TI2da9dHEp9I2x9iXz5WDvyVo7bDxAEc_JmkyxoysfZam3QU6owEREva6f3QAkIIZhxJIAuO_8ydToj0BeAwdRP2p7t5ebn8Dz9E2Wub6g7AvxE9Y5EAo6aUVa8h4tKHjNJA.hCVD125BMpGdXIxz.AqfTrzE.UfIBQI-7rb-ATEmAXMbZRg',
                'plaintext' => null,
            ],
            [
                'name' => 'padding',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.QR9YmYF0kQhBtegy5A9qwVFuq_lErwKObRsNV75fYhnGFZLMYKGMy3g3FGtjqfvRqSuXiNU6YHWkV7MYvKRizlae4tSzOSJpSHnoIGBGHV7j8C2Py_n0nfQrlhcJz-vsKdVeVwTGwFHFF1F3DOPv6KYsFFM4EwWapAooiFDn5dsTxmrrZI5Xih5KACmaEBtGs1gnxGL1wfJvxuvHlZIwr-bAvMHUAynDo1yjxVEmYluuhjzSs24myCp_pYjAguQb6YzrrDA8JeabhIm78cYmGv-2b08Q_RPkBc6QQ_2K9KcqhMByUi2seGOhWiG57U2gjsIONHjlbARwCLD2Ik4OWw.tEdUVgDyEpdZ9eWV.mbhxKu0.RSr1yqndMyyCg2MM4z_90g==',
                'plaintext' => null,
            ],
            [
                'name' => 'line break in a part',
                'token' => "eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.4WG7zGl1oIHJoKiSJWN7EexZtgNLjZdws0TgN4-YYYPdMtYKfo6aF06OwV90XpKnXocs5M9MruHUMP-Y4G_Hrd-GjcI0bBrTwQQugsOWtprLYARhEMWkuxtgwhzrlfC1_HlaztuN3msOBPj2a6kNY1M8XeodYeBAiAyDDBXWDMvXRgXlYP1xDl2sR78Zo2iDYZ1Md8ZhUt3Yr4dQlfw5Jl_zza4LQjFTyaIplRc5qYInAbgm8x8s51cy3WhLKiI5hJ89_mp07hAWzV3gxkI8Z62p0lPrg8T35kJxEESmxDDJLN49d_kVOTtUfk1K7dQiQsGw8pn1FNwhvxuOMjjGMg.AHzwGt1_Xc9w5y2L.cE\nz29Zc.XpG7iTtD8pxZQK8a-BPCSg",
                'plaintext' => null,
            ],
            [
                'name' => 'unused bits set',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.N8vw54YrL7jRlDZmeBq8BvceUQyOIHpO9E-Dj4cWyRm85_bzuCRqWIqULXlhcy-RsvFMZyEfsG5_oQyxGJhegP0TP6LWDxCuv9-0ujysFEIgxnoMeWgn8ewzZDrl1pB863YJNaqSC9RB29QXGMAwoz1U4803bF82EW1XVPWymwsznadCtu8gL0su-IwfJknwbJ6z0050lKwlugJZ54aTkhG5RLf28rx_SbvAaSb2l6uWW4edo7CPduqT2ZElghB1fK6b2SAcrLJ53-nJgE56vCS3fnaOC_KQmiWYjgfw56VDMWLkvpWmQGUL8cWnHB1BKz1-8SSu5lQt4NTS62q_3w.RoKD57fJHYNJPgyW.FkUUKRI.PjOMhnh5XvSRLZsyJeCTrB',
                'plaintext' => null,
            ],
            [
                'name' => 'RSA algorithm for an EC key',
                'token' => 'eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.AZqXkJTuza4p2xC-zQ0ZADoi6fxmsThZWf8_ojzeb3_PoVGt2ugsJQMpUt1rpymqq0bHSBZ_8ItgbSaucEJow0kO15iXVf90gNI3K5ru6nYp-Ktj-5V6pnaGMph1uzq6wcqPWcwsriEVdD8ANxV21vQcLoD_EkncMrWW9I0M2N0jsMqq6J20WTgjBqy5QMYozd6Lg6Has0tarhMqUI1Ap4akqhFY59wRyHrV-5jaDMvIhveZnTNCSw7J7GIIFEvJIgq4rMsq3kzUaAadLBLMexMARU3rRl9sONElDkA1OO7waPrNi50321rkt35P9GOx0gxMx6KOEWYDEDhyRiIJlg.e-RfOvalKFqzI7hX.wNuagMQ.RZdE5AoN4RM8NHVR7lLSOg',
                'key' => 'ec',
                'plaintext' => null,
            ],
            [
                'name' => 'EC algorithm for an RSA key',
                'token' => 'eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiJST1JSVUdQZ25zOUZMdFdzYXNEakFfS2twdEJHUTd6UlE0bFJUcmR0UDFVIiwieSI6IlpTVVBkM3VpQTNaYk5qWWVCYnNBYndfbDV4V1JHSTZrb1Z4MHgzSjhKLWsifX0.mc7lPCXMieMUHnqvufsq4166Ja6iVY2DSjaOVtMY3CzSiiDQRZWEQA.20g1c4dRYrJBBRew.jQydw9Q.xEyQd8pxRMOeCeeerU4JdA',
                'plaintext' => null,
            ],
            [
                'name' => 'epk that is missing',
                'token' => 'eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00ifQ.uby8wMDHnBRcUDuEV_x7wABJ2XnBEjVSLpoR0s2L1eHe_qwoxKnp6g.XXvtSorxu-L_GDe7.4Yuus20.aw-SuphOjDyl2Y_O0Mw83Q',
                'key' => 'ec',
                'plaintext' => null,
            ],
            [
                'name' => 'epk of another key type',
                'token' => 'eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiUlNBIiwiY3J2IjoiUC0yNTYiLCJ4IjoiTzJpdHFPcXNBTDVhMDhqVlZ6QzRHZHJmVW42VUwza2xLRGFlMHNNYU5HSSIsInkiOiI4Uk1udzlESURkLVo2T0lHcUxmSHpLZTlBMGotbG9KTjFxUWZlZzIwZ0pjIn19.Hh5PriiJOVD_lmmbdj1FQv7WBwiuAx1B7FyBAKjbBX1bNyV-ggVxVA.z_60rw2FjWoKPxR4.lAAQ9qc.JjWOnEi_NERHjrG8HIYwmw',
                'key' => 'ec',
                'plaintext' => null,
            ],
            [
                'name' => 'epk that names another curve',
                'token' => 'eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTM4NCIsIngiOiI5d205MWNBbWZyZmZWQ3VMWmZOR1JOUThpcE5Ed2l6ZTNfeTRKN2tRMHNBIiwieSI6Il9HSU45MGpjaGZkb3ZmYUNfNkxldzdRWkQxUThZWmkyRTg0eUZhSlI5R1kifX0._e9011afPYHhtZDj291ODbedHPKpisKY_rykwPYNn-k7S4m32Yvxkg.Xm5Q9BY5GV6Irdem.8R2t6KU.5630i55aGpyiUkWUfdTmRA',
                'key' => 'ec',
                'plaintext' => null,
            ],
            [
                'name' => 'epk on P-384',
                'token' => 'eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTM4NCIsIngiOiJsMUFFczRYcER1NTV4UGNFdVlvemI3dUl3V2xPT25lTE9WbXNwZGM4SE9CbTFJeGU1NWtvb2EyVzN1TDN1am5DIiwieSI6InkxZWszQ2pjaTIzOS0wSzgyaXlIWjdseWVTbHVCQ1Q5R3Ita1VRYmZzdmtqaFdGSF9wRmhPSm9CYzY1OGFBU3IifX0.IzXVxCIIYfJZ61z_nIHxoXy7wbsDUlbo5c_jAeylZa5BIp0kiq-BLQ.B6ja07CKktmiB3kc.EGd1e2g.ctNuaSmpNtNq9aVrW4AdMg',
                'key' => 'ec',
                'plaintext' => null,
            ],
            [
                'name' => 'epk with a private member',
                'token' => 'eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiJpMjVJMk14cXZTbW9LTEN2azFVbVIzekY2TmprSGxONjhYVnRDWThCSjRBIiwieSI6Im81ZlpJNDJSR09PUXZlV2RnMDgyLUFUU1hOajVDUDg0YTVtWHVmdTFuU3MiLCJkIjoiQVEifX0.Si511D4ROFiPK4N6Q9yVcfJtNjLPEm0Kuhsv935jATKYQK4q2Zk7PA.PM1VYzJ765SmEVyv.HEl19Go.2q0M9Ml_fdAnIeVz8MkOpg',
                'key' => 'ec',
                'plaintext' => null,
            ],
            [
                'name' => 'epk with a coordinate that is a list',
                'token' => 'eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOlsiS0cyMGxHV09VRFl0dEV3S3IyS2pRVlFPdUxlZU50N1JHckxDZnNwU05hSSJdLCJ5IjoiSXJWcTZ6RnJGel9oS1FwNVNPQU9jY21WV2FqLVRfSHd3alBCbURJQmZKVSJ9fQ.e3MYiIysw10BCfnOg-K8yGSj9Bfqrg12zfjVpIeASQct0ovfk5FA-Q.OzDJo_BoS81gL0FL.Ows2f0o.3XezDFBvyLUCxFf8--g7Lg',
                'key' => 'ec',
                'plaintext' => null,
            ],
            [
                'name' => 'epk that is not on the curve',
                'token' => 'eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiJrWUVDUFBPR0NFb1BxMXJ2aUl5TWthQzZzcnBoWFZiX1Z6LUdUVUNCSXI4IiwieSI6IkFRRUJBUUVCQVFFQkFRRUJBUUVCQVFFQkFRRUJBUUVCQVFFQkFRRUJBUUUifX0.ocEwMFgtHT6sSwSIKvPNphyQdFFoocKqJeji56SuUFy0qS9incol0Q.ecIedGNkUApzQ2c9.iY3pOY8.hD8sVcqC7V82W3Hlg10_Fg',
                'key' => 'ec',
                'plaintext' => null,
            ],
            [
                'name' => 'wrapped key changed',
                'token' => 'eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiJiakpTZGoxT3hvY0EtdUpJMHBCR0xqTEFoNXZrUFhNNk9vSW1WekhwRE1rIiwieSI6InhuNk0xRGpuWHlnMkNIWmhBZjlRU0tOd0xDeHBWcDdvaGEwUGJkTEpLLUUifX0.ATexuOd9VABEbCqGsBREhwtcMYBsxYNME87hdAuAsGK3efRsNkXDUA.B-GSY9uIGh_3NRkD.Jk6wygo.ZlPW0k6JcFxxTWSfO7ipdw',
                'key' => 'ec',
                'plaintext' => null,
            ],
            [
                'name' => 'apu that is a number',
                'token' => 'eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiI0dGVEQk1udmVmcUY2ZHAxbkFlTjE0aWtpWnV0OUplcHYwZkkzSVc4YUJrIiwieSI6IlhNOVc3NG9qbFhpWGVDUnRiRHZPZm1mVjBZVnJseGtSY2c1ZzAycmgxNUkifSwiYXB1IjoxfQ.9hwWwqLYSw9dAnktiZc0GEzCzcJkAAZK-7SP14ywTmkpIp2v0QILjA.PwNh2K0IUsv6_t1L.RAW83LE.a3SC4mwUOFqQq1M4fgoqfA',
                'key' => 'ec',
                'plaintext' => null,
            ],
            [
                'name' => 'apu that is not base64url',
                'token' => 'eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiJUYk9NVTJ3NmZ1cW1PYVdDZGNGNVJzM3A4NU5Fb21ZRW80ZmpteEdXSGxNIiwieSI6Ikdndnhya3prS0NSNWFUUk54a2t0UWRrU2M5QVhLbHh1c2t1RnFLcXU5eFkifSwiYXB1IjoiISJ9.127ap0PI2Uo-R-bJsKS1b2T4y0fFXYHgSZH4vx9qjBcWRyHGhDoyJQ.-a4R9S4_Kh_KCzBl.ffaaSzQ.ymxtIrFDjBvpIou7KGJD3g',
                'key' => 'ec',
                'plaintext' => null,
            ],
        ],
        'privateKeyPem' => "-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQDhsvRvmAqU/WfV\nYAAUTL/IAxriV2B1qRbLSULfA7FQafWrOQo35/HZ1x5SGjZkEJE/4DO51pFBcvo2\n++vBwbY2DZq4xerSjHiRivAJFWxg0dnp+VRTMzNMA2d2DQpepclv6BluSHLOxep4\n0Y/KOJcFQ9hQ8nq2oi0NQ20Z225P122DiX/SR6myhkp0tJgtf5ONRZl8FMTP2Bh0\n0/KuK+S98O5H324CTWYuHfF2tv9wDELeZY9YUnyiiSOstgOZ5MOOLOQspYY+rxf6\nox9Ga9GtqhuDwCOxkmg9clyPzSYd6Qi6wSElnozF7nuiugDn8ZwMPn90Wc3L9usC\nK6FU4MmxAgMBAAECggEAFiP1AKF8oEL/lZn2SAeDZL6RO5TwvHoa51RHgBMfqNDM\nLcDJtNRHEGSe79TscwKBDTAUQu2+kBoUW6J47SfwlPreq7OWppLrHPPxOiLk39aW\nNvKjiAnkxVcsJhN/aet/iD/PhtcKlCgsKS/9mAvXHMgcB0zSJupf2wY7RKcW+jPr\nt6RMLs2AKYox5rfop+vj9ImWtjqCVl9HsjD6Sj4982WRCvw+hHWXOeP91bXo537c\nTG/8kCG2K2//USdmu+lCOFLPLAiRO9fY2eNsXz4bW85k5QLfEHzINNMxBCcc/Ekn\nEuKAhqsThYifjGyP7ZUMB91a8daGasnmg/nqxSmwFQKBgQD3Gia57oSncKJtijWt\nOFUXPLcfM4WI3QxPN06NRqnVJcYJQriSt7iLrKjLsHYAJ4gnxCv9BysBCU9xDPZJ\nDrX8X1Y0xncv5vUi11yljck2ToIZRFRyezoc/luxATDzItOovjduJs1U0Qk+KXCa\nuE+pE1cZJnq7cGxcc9h64wzRVwKBgQDp04EfXDqCPGF542AphV7kn/mVFtsblHBb\njvcP0sLCjtRFAMzN9q1lGTOJLQnSlu4dHxJPN2FJ8AZ/40tM/NP79eU9SFOjN8my\nzxX3AcPAr6Q3yfZXSRDzD86QL/Qx48iWqEG6mBk+nzzhNb+R0pNFZv1ZCVzuY1VO\nVPenp+ywNwKBgEypBFKyuNzpiLrLIhP3Yg6ve3Bmn4ryaRs6YVhbD91ctq+wz2pV\nLR/IFSX8PN+XZBpSNgNt8d2Ecez0xIOt2K/PNANzfw6RbIO+pLOH5WC/woTsOfa6\nXDEaiH/FitYje97iBHhb+V/S6jcqzBB0FeKyaVcYJQN5wWR9XC/juNpJAoGBANiK\nOoXkT3rUmCDc5O0OyjZHwEbFh9wet37TAxHwSNUMmJ/egcwrqaB6mjNrNjGD/LeT\nUs1xp/NlCV/eCpodeeNYcRczp+D7hRrGlLzPMY18G0RfEHb8/2lZNh5pime5XsXG\nxDgdKyPHLAYUVHii3ifjnLOb7CgIbbPBFCh7ZsI5AoGAHNFetSNcRzQ542aY6L5B\n91IJnurhbNuF2E+t5jo4hBP2Ced4SSJAdqrZUZP1EO6xT0rV32C4hw46wFeIQBmc\nTXCtZ12XooRKOw1clnb1TzJZPC58+j3rW3Dxvq8qpaez4met0ZYSx4oYic9hg/8h\nRn2g69lia6pzpn8YKu87Ap8=\n-----END PRIVATE KEY-----\n",
        'ecPrivateKeyPem' => "-----BEGIN PRIVATE KEY-----\nMIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgY4zq4VEmWxS40SUV\ns4bwqu/MtxjflMDDcQkCGqFe0OChRANCAAT8R6r+7EQA8mpYDrXxKteQU62Wo5ZD\nfAnaJHexKVcwFK0VRDXti/s3aRfpBU3HO/wK6M9Qw0vGSWtIxsyNAp0a\n-----END PRIVATE KEY-----\n",
        'weakPrivateKeyPem' => "-----BEGIN PRIVATE KEY-----\nMIICdgIBADANBgkqhkiG9w0BAQEFAASCAmAwggJcAgEAAoGBALh+UuP+F01yA5p7\nnaTNShEqS40Ox7z1zO3j/3HKUYTI63C14+TaUI4E4bXf/8U85libpjXK+dVY1kfF\nJvRYO7LJlL+2B/1mj86RUsFCcPKozCXqHnIk/2JNHI9KoQZ20y0/HK/A5hMFJjcs\nbRRPdUkZSQLiG80f/l0Y6q7PdI09AgMBAAECgYBoT5QSMBGAyhvbdlT1XtSny+AX\niunHnroVLrm43okkqGzltxF4zS6KfZwYNuPn4rziEG7zLyX+SFIvFfsmX9SwFHQk\nnJo1/HejeSR9sC0eSzIs1Hcoo1amPoBR6HnOxVsABJ98rpemoyQxkUn41JJ0c9pJ\n38YoQNmA4oSNGIaFCQJBAO/Ljo6vQrVkf1G9NosCD5Dhim9YeSnOgT4UAFgVcgaR\nJW2kJZrTVRw7EyGmu/NzT3LuKpo+FZacAhq9/k+5Rp8CQQDE9gz1xuS8C9jd8t/e\nx8JUXZH39iWtjeqZSgYQaD1L1gy9bMIKaG43xS3CbbtKSNpPKQUshUwnDzBPV+14\nCaqjAkEAx1w+2xWOqmwxBe3/aLZ/5n38r/GoWj+bZ9cNKi46LIeDzJHJydylR+E9\nWJ7cZ9yYUv77YFz5acuuXDlVM0bgFQJAKNMXPJpNLu0FtntxC6w8C2CZsNvEU4Tm\n6378Yso4ak+jtF+mmKGstsKYCYTVHUCcf2vxNpkqf64WRVvkTM00IQJAMRKUG6ky\nTdJZwr+QrGVNiRKuQNJqqC9Vw7kIrNy6xxSw6aWlnQNKcafM2W+LnUybZmG4jrYp\nTtIaRPtsOIoq4g==\n-----END PRIVATE KEY-----\n",
    ];

    /** @param list<mixed> $arguments */
    #[DataProvider('applicationContractsRules')]
    public function testApplicationContracts(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        self::holds($contract, $rule, $arguments, $refused);
    }

    /** @return iterable<string, array{TestCase, string, list<mixed>, bool}> */
    public static function applicationContractsRules(): iterable
    {
        yield from self::rules(new class ('contract') extends ZitadelLogoutReceiverContract {
            #[\Override]
            protected function createReceiver(): ZitadelLogoutReceiverInterface
            {
                $issuer = ZitadelFakeIssuer::create();
                $secrets = [new ZitadelSecret(str_repeat('k', 32))];
                $lifetime = new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT8H'));
                $config = new ZitadelAuthConfig(
                    $issuer->issuer,
                    new ZitadelClientId('app'),
                    new ZitadelSecret('client-secret'),
                    'https://app.example.com/auth/callback',
                    $secrets,
                    $lifetime,
                );
                $store = new ZitadelStoredSession(new ZitadelMemoryStore(), new ZitadelSealer($secrets), $lifetime, new ZitadelFixedClock());
                $options = new ZitadelAuthOptions(sessionSource: $store);

                return new ZitadelAuth($config, ZitadelHttp::from($issuer->httpClient(), new Psr17Factory()), new ZitadelMemoryCache(), $options)->logout->backChannel();
            }

            #[\Override]
            protected function createRequest(string $body): ServerRequestInterface
            {
                return new ServerRequest('POST', 'https://app.example.com/', ['Content-Type' => 'application/x-www-form-urlencoded'], $body);
            }
        });

        $issuer = ZitadelFakeIssuer::create();
        $auth = new ZitadelAuth($issuer->config(), ZitadelHttp::from($issuer->httpClient(), new Psr17Factory()), new ZitadelMemoryCache());
        $api = $auth->resource(new ZitadelResourceUrl('https://api.example.com'));
        $case = new class ('contract') extends ZitadelTokenVerifierContract {
            public ZitadelTokenVerifierInterface $part;
            public ZitadelExpectation $want;
            public ZitadelAccessToken $good;

            #[\Override]
            protected function createVerifier(): ZitadelTokenVerifierInterface
            {
                return $this->part;
            }

            #[\Override]
            protected function createExpectation(): ZitadelExpectation
            {
                return $this->want;
            }

            #[\Override]
            protected function createToken(): ZitadelAccessToken
            {
                return $this->good;
            }
        };
        $case->part = $auth->verifiers->local();
        $case->want = $api->expectation();
        $case->good = $issuer->user('ada')->token('https://api.example.com');
        yield from self::rules($case, ['testRefusesAForgedToken', 'testRefusesATokenForAnotherAudience']);

        $sessions = new ZitadelSessions(
            new ZitadelCookieSession(
                new ZitadelSealer([new ZitadelSecret(str_repeat('k', 32))]),
                new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT8H')),
                new ZitadelFixedClock(),
            ),
            null,
            new ZitadelFixedClock(),
        );
        foreach ([$api->guard(), new ZitadelLoginGuard($sessions, new ZitadelV4Dialect()), new RefuseAll()] as $guard) {
            $case = new class ('contract') extends ZitadelGuardContract {
                public ZitadelGuardInterface $part;

                #[\Override]
                protected function createGuard(): ZitadelGuardInterface
                {
                    return $this->part;
                }

                #[\Override]
                protected function createRequest(): ServerRequestInterface
                {
                    return new ServerRequest('GET', 'https://app.example.com/private');
                }
            };
            $case->part = $guard;
            yield from self::rules($case);
        }

        yield from self::rules(new class ('contract') extends ZitadelTokenSourceContract {
            #[\Override]
            protected function createSource(): ZitadelTokenSourceInterface
            {
                return new class implements ZitadelTokenSourceInterface {
                    #[\Override]
                    public function token(): ZitadelAccessToken
                    {
                        return new ZitadelAccessToken('token');
                    }
                };
            }
        });
        yield from self::rules(new class ('contract') extends ZitadelLoginHookContract {
            #[\Override]
            protected function createHook(): ZitadelLoginHookInterface
            {
                return new class implements ZitadelLoginHookInterface {
                    #[\Override]
                    public function afterLogin(ZitadelUserSession $session): ZitadelUserSession
                    {
                        return $session;
                    }
                };
            }

            #[\Override]
            protected function createSession(): ZitadelUserSession
            {
                return new ZitadelUserSession(
                    new ZitadelSessionId('s'),
                    new ZitadelUserId('u'),
                    new ZitadelTokenSet(new ZitadelAccessToken('a')),
                    1_700_000_000,
                    1_700_000_000,
                    new ZitadelFixedClock(1_700_000_000),
                );
            }
        });

        foreach ([new ZitadelV4Dialect(), new ZitadelV5Dialect()] as $dialect) {
            $case = new class ('contract') extends ZitadelDialectContract {
                public ZitadelDialectInterface $part;

                #[\Override]
                protected function createDialect(): ZitadelDialectInterface
                {
                    return $this->part;
                }
            };
            $case->part = $dialect;
            yield from self::rules($case, ['testRefusesClaimsWithoutASubject']);
        }

        yield from self::rules(new class ('contract') extends ZitadelRegistrationContract {
            #[\Override]
            protected function createRegistration(): ZitadelRegistrationInterface
            {
                return new ZitadelFixedRegistration(new ZitadelIssuer('https://login.test'), new ZitadelClientId('app'));
            }

            #[\Override]
            protected function createServer(): ZitadelServerMetadata
            {
                return ZitadelServerMetadata::fromArray(new ZitadelIssuer('https://login.test'), ['issuer' => 'https://login.test']);
            }
        });
        yield from self::rules(new class ('contract') extends ZitadelTokenStoreContract {
            #[\Override]
            protected function createStore(): ZitadelTokenStoreInterface
            {
                return new ZitadelMemoryTokenStore();
            }
        });
    }

    /** @param list<mixed> $arguments */
    #[DataProvider('credentialAndGrantContractsRules')]
    public function testCredentialAndGrantContracts(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        self::holds($contract, $rule, $arguments, $refused);
    }

    /** @return iterable<string, array{TestCase, string, list<mixed>, bool}> */
    public static function credentialAndGrantContractsRules(): iterable
    {
        $secret = new ZitadelSecret('0123456789abcdef0123456789abcdef');
        foreach ([
            new ZitadelPublicCredential(new ZitadelClientId('app')),
            new ZitadelSecretCredential(new ZitadelClientId('app'), $secret),
        ] as $credential) {
            $case = new class ('contract') extends ZitadelCredentialContract {
                public ZitadelCredentialInterface $part;

                #[\Override]
                protected function createCredential(): ZitadelCredentialInterface
                {
                    return $this->part;
                }
            };
            $case->part = $credential;
            yield from self::rules($case);
        }
        foreach ([
            new ZitadelCodeGrant('c', 'https://app.example.com/cb', 'v'),
            new ZitadelRefreshGrant(new ZitadelRefreshToken('r')),
            new ZitadelServiceGrant(),
            new ZitadelAssertionGrant(self::signer(), new ZitadelUserId('u'), new ZitadelIssuer('https://id.example.com'), new SystemClock()),
        ] as $grant) {
            $case = new class ('contract') extends ZitadelGrantContract {
                public ZitadelGrantInterface $part;

                #[\Override]
                protected function createGrant(): ZitadelGrantInterface
                {
                    return $this->part;
                }
            };
            $case->part = $grant;
            yield from self::rules($case);
        }
    }

    /** @param list<mixed> $arguments */
    #[DataProvider('deciderContractRules')]
    public function testDeciderContract(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        self::holds($contract, $rule, $arguments, $refused);
    }

    /** @return iterable<string, array{TestCase, string, list<mixed>, bool}> */
    public static function deciderContractRules(): iterable
    {
        yield from self::rules(new class ('contract') extends ZitadelDeciderContract {
            #[\Override]
            protected function createDecider(): ZitadelDeciderInterface
            {
                return new ZitadelRoleDecider();
            }

            #[\Override]
            protected function createQuestions(): array
            {
                $user = new ZitadelPrincipal(ZitadelPrincipalKind::User, new ZitadelUserId('u'), new ZitadelClaims([]), roles: ['a' => []]);

                return [new ZitadelQuestion($user, new ZitadelRole('a')), new ZitadelQuestion($user, new ZitadelRole('b'))];
            }
        });
    }

    /** @param list<mixed> $arguments */
    #[DataProvider('keyContractsRules')]
    public function testKeyContracts(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        self::holds($contract, $rule, $arguments, $refused);
    }

    /** @return iterable<string, array{TestCase, string, list<mixed>, bool}> */
    public static function keyContractsRules(): iterable
    {
        $signer = self::signer();
        $case = new class ('contract') extends ZitadelSignerContract {
            public ZitadelSignerInterface $part;

            #[\Override]
            protected function createSigner(): ZitadelSignerInterface
            {
                return $this->part;
            }
        };
        $case->part = $signer;
        yield from self::rules($case);

        $case = new class ('contract') extends ZitadelAlgorithmContract {
            /** @var \Closure(): ZitadelSignerInterface */
            public \Closure $make;

            #[\Override]
            protected function createAlgorithm(): ZitadelAlgorithmInterface
            {
                $algorithm = ZitadelStandardAlgorithms::named('ES256');
                self::assertNotNull($algorithm);

                return $algorithm;
            }

            #[\Override]
            protected function createSigner(): ZitadelSignerInterface
            {
                return ($this->make)();
            }
        };
        $case->make = self::signer(...);
        yield from self::rules($case);

        $cases = self::JWE['cases'];
        $case = new class ('contract') extends ZitadelDecrypterContract {
            public string $pem;
            public string $sealed;

            #[\Override]
            protected function createDecrypter(): ZitadelDecrypterInterface
            {
                return ZitadelPemDecrypter::fromPem($this->pem);
            }

            #[\Override]
            protected function token(): string
            {
                return $this->sealed;
            }

            #[\Override]
            protected function plaintext(): string
            {
                return 'hello';
            }
        };
        $case->pem = self::JWE['privateKeyPem'];
        $case->sealed = $cases[0]['token'];
        yield from self::rules($case, ['testRefusesAChangedToken', 'testRefusesWhatIsNotEncrypted']);
    }

    /** @param list<mixed> $arguments */
    #[DataProvider('portContractsRules')]
    public function testPortContracts(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        self::holds($contract, $rule, $arguments, $refused);
    }

    /** @return iterable<string, array{TestCase, string, list<mixed>, bool}> */
    public static function portContractsRules(): iterable
    {
        yield from self::rules(new class ('contract') extends ZitadelCacheContract {
            #[\Override]
            protected function createCache(): ZitadelCacheInterface
            {
                return new ZitadelMemoryCache();
            }
        });
        yield from self::rules(new class ('contract') extends ZitadelLockerContract {
            #[\Override]
            protected function createLocker(): ZitadelLockerInterface
            {
                return new ZitadelFileLocker();
            }
        });
        foreach ([new SystemClock(), new ZitadelFixedClock(1000)] as $clock) {
            $case = new class ('contract') extends ZitadelClockContract {
                public ClockInterface $part;

                #[\Override]
                protected function createClock(): ClockInterface
                {
                    return $this->part;
                }
            };
            $case->part = $clock;
            yield from self::rules($case);
        }
    }

    /** @param list<mixed> $arguments */
    #[DataProvider('proofAndStepContractsRules')]
    public function testProofAndStepContracts(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        self::holds($contract, $rule, $arguments, $refused);
    }

    /** @return iterable<string, array{TestCase, string, list<mixed>, bool}> */
    public static function proofAndStepContractsRules(): iterable
    {
        $signer = self::signer();
        $sender = new ZitadelHttpSignatureSender($signer, '', new ZitadelFixedClock());
        $case = new class ('contract') extends ZitadelProofSenderContract {
            public ZitadelProofSenderInterface $part;

            #[\Override]
            protected function createSender(): ZitadelProofSenderInterface
            {
                return $this->part;
            }

            #[\Override]
            protected function createRequest(): RequestInterface
            {
                return new Request('GET', 'https://api.test/a');
            }
        };
        $case->part = $sender;
        yield from self::rules($case);

        $case = new class ('contract') extends ZitadelProofCheckerContract {
            public ZitadelProofCheckerInterface $part;

            #[\Override]
            protected function createChecker(): ZitadelProofCheckerInterface
            {
                return $this->part;
            }

            #[\Override]
            protected function createRequest(): ServerRequestInterface
            {
                return new ServerRequest('POST', 'https://api.test/a');
            }
        };
        $case->part = new ZitadelHttpSignatureChecker([$signer->publicKey()], new ZitadelFixedClock(), new ZitadelReplayGuard(new ZitadelMemoryCache()));
        yield from self::rules($case, ['testRefusesARequestWithoutAProof']);

        $random = new \Random\Engine\Secure();
        foreach ([
            new ZitadelStateStep($random),
            new ZitadelPkceStep($random),
            new ZitadelIssuerStep(),
            new ZitadelResourceStep(new ZitadelResourceUrl('https://api.example.com')),
            new ZitadelAssuranceStep(new ZitadelAssurance(), []),
        ] as $step) {
            $case = new class ('contract') extends ZitadelAuthorizeStepContract {
                public ZitadelAuthorizeStepInterface $part;

                #[\Override]
                protected function createStep(): ZitadelAuthorizeStepInterface
                {
                    return $this->part;
                }
            };
            $case->part = $step;
            yield from self::rules($case);
        }
    }

    /** @param list<mixed> $arguments */
    #[DataProvider('sessionContractsRules')]
    public function testSessionContracts(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        self::holds($contract, $rule, $arguments, $refused);
    }

    /** @return iterable<string, array{TestCase, string, list<mixed>, bool}> */
    public static function sessionContractsRules(): iterable
    {
        $sealer = new ZitadelSealer([new ZitadelSecret(str_repeat('k', 32))]);
        $lifetime = new ZitadelLifetime(new \DateInterval('PT1H'), new \DateInterval('PT8H'));
        $clock = new ZitadelFixedClock(1_700_000_000);
        foreach ([
            new ZitadelCookieSession($sealer, $lifetime, $clock),
            new ZitadelStoredSession(new ZitadelMemoryStore(), $sealer, $lifetime, $clock),
        ] as $source) {
            $case = new class ('contract') extends ZitadelUserSessionSourceContract {
                public ZitadelUserSessionSourceInterface $part;

                #[\Override]
                protected function createSource(): ZitadelUserSessionSourceInterface
                {
                    return $this->part;
                }

                #[\Override]
                protected function createRequest(array $cookies): ServerRequestInterface
                {
                    return new ServerRequest('GET', 'https://app.example.com/')->withCookieParams($cookies);
                }

                #[\Override]
                protected function createSession(): ZitadelUserSession
                {
                    return new ZitadelUserSession(
                        new ZitadelSessionId('s'),
                        new ZitadelUserId('u'),
                        new ZitadelTokenSet(new ZitadelAccessToken('a')),
                        1_700_000_000,
                        1_700_000_000,
                        new ZitadelFixedClock(1_700_000_000),
                    );
                }
            };
            $case->part = $source;
            yield from self::rules($case);
        }
        yield from self::rules(new class ('contract') extends ZitadelUserSessionStoreContract {
            #[\Override]
            protected function createStore(): ZitadelUserSessionStoreInterface
            {
                return new ZitadelMemoryStore();
            }
        });
        yield from self::rules(new class ('contract') extends ZitadelSessionIndexContract {
            #[\Override]
            protected function createIndex(): ZitadelUserSessionStoreInterface&ZitadelSessionIndexInterface
            {
                return new ZitadelMemoryStore();
            }
        });
    }

    /**
     * One row for each rule of a contract over one part.
     *
     * @param list<string> $refusals the rules whose call must throw
     * @return iterable<string, array{TestCase, string, list<mixed>, bool}>
     */
    private static function rules(TestCase $contract, array $refusals = []): iterable
    {
        $class = new \ReflectionClass($contract);
        $parent = $class->getParentClass();
        self::assertNotFalse($parent);
        $label = $parent->getShortName();
        if ($class->hasProperty('part')) {
            $part = $class->getProperty('part')->getValue($contract);
            self::assertIsObject($part);
            $label .= ' of ' . new \ReflectionClass($part)->getShortName();
        }
        foreach ($class->getMethods(\ReflectionMethod::IS_PUBLIC) as $method) {
            if (!str_starts_with($method->name, 'test')) {
                continue;
            }
            $rows = array_map(
                static fn(\ReflectionAttribute $row): array => $row->newInstance()->data(),
                $method->getAttributes(TestWith::class),
            );
            foreach ($rows === [] ? [[]] : $rows as $index => $row) {
                yield $label . ': ' . $method->name . ($rows === [] ? '' : ' #' . $index)
                    => [$contract, $method->name, array_values($row), in_array($method->name, $refusals, true)];
            }
        }
    }

    /** @param list<mixed> $arguments */
    private static function holds(TestCase $contract, string $rule, array $arguments, bool $refused): void
    {
        $thrown = null;
        try {
            new \ReflectionMethod($contract, $rule)->invoke($contract, ...$arguments);
        } catch (ZitadelAuthException $e) {
            $thrown = $e;
        }
        if ($refused) {
            self::assertNotNull($thrown, $rule);
        } elseif ($thrown !== null) {
            throw $thrown;
        }
    }

    private static function signer(): ZitadelPemSigner
    {
        $key = openssl_pkey_new(['private_key_type' => OPENSSL_KEYTYPE_EC, 'curve_name' => 'prime256v1']);
        self::assertNotFalse($key);
        openssl_pkey_export($key, $pem);
        self::assertIsString($pem);

        return new ZitadelPemSigner(new ZitadelSecret($pem), 'ES256');
    }
}
