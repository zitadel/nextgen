<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Logout;

use Nyholm\Psr7\Response;
use Nyholm\Psr7\ServerRequest;
use PHPUnit\Framework\Attributes\DataProvider;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;
use Psr\Log\NullLogger;
use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelClientId;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelResourceUrl;
use Zitadel\Auth\Identifier\ZitadelServerSessionId;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Jose\ZitadelKeySet;
use Zitadel\Auth\Jose\ZitadelPublicKey;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Logout\ZitadelBackChannelReceiver;
use Zitadel\Auth\Logout\ZitadelLogoutStartOptions;
use Zitadel\Auth\Logout\ZitadelLogoutTarget;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Port\ZitadelFileLocker;
use Zitadel\Auth\Port\ZitadelHttp;
use Zitadel\Auth\Port\ZitadelMemoryCache;
use Zitadel\Auth\Port\ZitadelServices;
use Zitadel\Auth\Session\ZitadelCookie;
use Zitadel\Auth\Session\ZitadelMemoryStore;
use Zitadel\Auth\Session\ZitadelSessionIndexInterface;
use Zitadel\Auth\Session\ZitadelStoredSession;
use Zitadel\Auth\Session\ZitadelUserSessionRecord;
use Zitadel\Auth\Testkit\ZitadelFixedClock;
use Zitadel\Auth\Testkit\ZitadelScriptedTransport;
use Zitadel\Auth\Tests\AuthTestCase;
use Zitadel\Auth\Tests\HostedFixture;
use Zitadel\Auth\ZitadelAuth;
use Zitadel\Auth\ZitadelAuthOptions;

final class LogoutTest extends AuthTestCase
{
    use HostedFixture;
    private const array LOGOUT = [
        'cases' => [
            [
                'name' => 'by session',
                'token' => 'eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImEiLCJzaWQiOiJzMSJ9.RTHbjq1B0HPReio4ytoRDGGOvxSskpwvefxOPUe44wf93agdRN5BbglCvmjAtpdb8QsCKPUQNskZCnu2ItbscFOVdCH02umnfm9ZoAEbllIudvu2X8lGuFVkBSwVz79U4v7vR5tkU8nVNLzJ1IV-AKivUXpciQSyqC18ZLMRjxdCWK10eZDYWRdGlZuAuuaGnUu1-1PGsgr2IsgvSTuDHeKXAxtl03UN1-OlKopm44x9KeWftFrElHU7sm89AgvWCNSJVtKxC6dXfy_VMXht2otIprCMS6QfcBaWrqT6rD61LxpFppBSvg73yo4H-vo0kQtbN8rCjPWHG_g6a9Fcdw',
                'accepted' => true,
            ],
            [
                'name' => 'by user, type JWT',
                'token' => 'eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImIiLCJzdWIiOiJhZGEifQ.V4JmqHmeQjh6W7QMCZinsSqsZYUyc9JV2-zXTMg3_L7hXZ2aUQBFTuDVGpg3LrcymHTe1Gy7sZIU5DShNZe-fgoe18WPzuN0Yv500b9hqRUF2zfEfJaSukYi_N_7lmM8y-vO0mMP_zEgi0NKJTYAkRoHSJyBR_85GB3fD9QR49p5DE7ZBJivgC-4zDosYumeQs87lkDxr0a--50j2q84pegTNGua2NAhykXBxJo30bcukso9GBOfKyVw9_vFGiuwuIvdUebre6dp4RWzYHO8jkRtOkJECiRJVnkUbYOcQSf9FAgzG3z_43DAurEqn5sSYDtsVf663Z2IkDQS8wRC3A',
                'accepted' => true,
            ],
            [
                'name' => 'no event',
                'token' => 'eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiYyIsInNpZCI6InMxIn0.aIxmOMgTq5K0VCozfLBe-OkgkNPXrkPASl0nY9vlZ9gu5-Zx9cOVYuOfQeoCR7ylpkX2SE0EV4yTO-ZmPzwqSscnbuK0iVCoOTcAkyOBnTP5cinIBm8UXYVerOOEoeSXliiLMsV6EYZ5wVUynS1Ok2Z-dNGRSiAeIbATQDmiUTUkvxbbGP3hwxCGMTXCGsnlblRGiwNT1aQp1mC55XVKY9-2eR3_t-Fkk16MFepx2S5MdbU2g7epY68irV91wyUvGBY3erwkI2TpzYWzU4l989CUoryAwxnoDPiVQSZ4-u5sBurwRHYvJr3obNuXsyoeSHl5vtaUpF7gaBA5rHWrhQ',
                'accepted' => false,
            ],
            [
                'name' => 'with nonce',
                'token' => 'eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImQiLCJub25jZSI6Im4iLCJzaWQiOiJzMSJ9.HyEJX9SCDq4yhPtsTIVOqoEWw-wa4EhU0EsKnYJCSuPupMqiUDNR0jXZyycG_c0rTt3apBI7LZ5K1obr9MxomWuITgn8rklsllWLmN5aIdIkMZjITmRi_5ExIRcEe4JqpyrXQUdGQMj5sipcPEBberqpm1wGnuZe54HR5K6yvxXxak4WUdBVHIRrWQt7QginuzvXzB_TMqq7S6Ftt6zIH8z9vCsYc1o9qSfu4EKPegeg9_23Hy2KO8SSMFysFKE_eNs-NKyptz57IsMeDHKf738DtaCIq6s_R8BaTB-aaDkxYev03ysOAHwta_EaJEMTXIMpHfKY6bebAOpXb013HQ',
                'accepted' => false,
            ],
            [
                'name' => 'wrong audience',
                'token' => 'eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJvdGhlciIsImV2ZW50cyI6eyJodHRwOi8vc2NoZW1hcy5vcGVuaWQubmV0L2V2ZW50L2JhY2tjaGFubmVsLWxvZ291dCI6e319LCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiZSIsInNpZCI6InMxIn0.I-Ghm7aR4kWidOUlIvJwydrViKGSpriCJfCiGZ1mVZo5nIdRUJ1rZg-u5BHcXhJH_Eya2NpYotKGyQHYB6Hztz7CYPH1eMMZUCWD3xzPLmzrcn3yLDV8wCVMdLb9QyTpuIn02YBqWUQjqdnCbAsIgjtgbWttFD77YFqiXJKTHXv2Ah2qO5bfIwsc-AoeIp9MfSuvWlGAhoys0yLQ47tMQ3wJDUXcHzfqtIldplAGfI3zy3kn7_FdN1oD51VlR5TgEkpiqDm4zry80Y6-WKbnPyYPHbVphfGtfIgBSmKZEjD1dwGTVI9USMtuU38eWlyngPC1kxj2103C0E4QwfLVXQ',
                'accepted' => false,
            ],
            [
                'name' => 'wrong issuer',
                'token' => 'eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZXZpbC5leGFtcGxlLmNvbSIsImp0aSI6ImYiLCJzaWQiOiJzMSJ9.clydkLoJWL-_DEXBQZ_24AJS-KZFpi343EwmPogEQDXlBHtQdboGKQJ6slCu5xJq2WYU8_Q_X6E2eD4c92wkCezB6u85jCcYwSSwuic-ZYMF2YOmg_xAoK9kc0-YYNr6DuqYSi-MIBLnTBfWEAB458MsM1kjV3qWFJj31l4ZW8sw816-xUes_f_vO8ypOpCM-5MnKUe4GQEn_7MisN_cDk8w1gxSGLm3BLbxvksnDxOZFmGQ5sCoRTGlc3LY7J30Y7zx-n-t51nCgV-EtM6wIwJhVB8_lNa8sbSPONLt7qWgA8dtxYR1qefSmM0tziMMnDcnjS5iBdYxmCngbcT9vw',
                'accepted' => false,
            ],
            [
                'name' => 'expired',
                'token' => 'eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTYzMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImciLCJzaWQiOiJzMSJ9.L0C6TWhY5iGs2K8Catd3B6g6KBo5JIkbSeVLVJdDGZOGcqWOtpUFCKQ-bNMrSwoy_UijwLp0RxK8I1tiwul6daiRoDeEj8FPY016QUb3EOCy-7uonz4asq_JXLSsn5Q4Sabn05jrqmuayoI4cYYcwaweoCMrqz1bIQGr8MV8tJWBQ22M2oDGf1hglNmvOZj5IJroTmvDYwuvIwrSWsMq7GgNHppjeYrbTv7snAugq39f6eYOZG5nFRyyU5oEaGlZyACU4UVX-ryfZU1bdprbsMFOuboJ3y1V-5B3aIBnBC6lJArpnXa01EjeF94jDiFkCiZcLxsXgBuvOOsfWKAHJg',
                'accepted' => false,
            ],
            [
                'name' => 'no token ID',
                'token' => 'eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsInNpZCI6InMxIn0.Ze1XbfiZEBccodCc7BeGomAng0o4flLv-A9BhkSqxUFzgn6YTJfpC97wPydz9B95Nn4LUOGT0ZRyxQpRTpzEhrhF5DC-QzFsllTCCbNXd1BtZiVNXnmg6ksySF1jBWj22oFoFd01fOMGl6wRXC_wKhhFpES1ZBmrjto2oPc-TwPD6AoW0IG5mMYcErxGIo6VKYwU-sJfCgqI5tktR4Na3IoB0lqBn9zP42sxKDhUvQ85m0e6Wctpy3Sv5JGUYKDLfWqjEMsXMU5ObNHBGOwtc2Vb5gDQzyYicV-O8Z5CKgv-gmR4xYG1Og9ib1mBj4nqqUTT0XYspQu4CgXNtFRfpQ',
                'accepted' => false,
            ],
            [
                'name' => 'no user and no session',
                'token' => 'eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImgifQ.gvgS2FPIsW9-UywMx-E3ZaqE2ICGANOhMhHOh5BKPHNIdiqF7H1bwAl77od44LI8M-_dkBevWdRL5KKLBTKroVT6ciWnphdDNbdDJYNdFiQse02_O9J3BZ6Mq4sBWuvYpcinaeO8YPLB4dcWoF78lkpNdJCiKScV2sLxVFr9sEECij2lJqCgkfxdLAWvvXz_CcdWN1C1OschaBLYWHqNao-UXZeP1q38MXbz5jQlQ8Bck06Ea68lR04NrzLX5XxO16hRjVYV3av17SnUbh5wODcJ2Hq65dXOiZV-jkKApybjlJZTZZOBjKrAqmKpsum_pKjD2aFye96tgmwkMg0v3A',
                'accepted' => false,
            ],
            [
                'name' => 'access token type',
                'token' => 'eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImkiLCJzaWQiOiJzMSJ9.iCnt7jkTrk0Sgviat4SxU4Ewe2i7HxgjS5V53sYVcEwFMiUMbrOVLXeGdXwg-MSq9fCFQ8Qku08QydWeytMLWXSJyroKcJkl9ddMxkI7JrTY5AY16HFAEUwMSxShTkUsYE8IeYfpPCkiibE8MVEu-W5ufjoXIIFqWh1y2R8PAy0D1FZ5c15kYngK5LLNQZIjfH_i5Cw-z76UJ0e4W3wiVX5z0FflnzZshSy03DUyPqzDMEbB2ljJVwe56GC59ZvR9BaQBxb6vRdYTBEnBLZ_a-Qrh1NClfQk8MnC8BjlFHaIk0_iNkQGJzKtj6X70KHPwPoSDT7RAAWQKjERw_QFfg',
                'accepted' => false,
            ],
            [
                'name' => 'wrong key',
                'token' => 'eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImsiLCJzaWQiOiJzMSJ9.ClqV9bu5QwXiqGAWSrLWo9QEnyxF1ra8ZjF2ypd8Hdk2p4l58yjs95ZcFzxivwreQpcG8d3IlZyXlDDB1VMAwfRmM1Ykzg0iTnigtUbkEr_e5Za9uLUyjuVu6kHC3bTQD8pXUs4pFa9jlwLZEHUYaV52R-Z1Rvg0C-9qye-0yJdNSbbgRr5GqrwQ4mmaTRy8WBTRaCAj46k-UnIXnkTXJpedDm07zsVoFplBdt_9yV4krp3mGC3EilhsKc8APpvQUAdVzPlpgQ_K-RVkScU6j8Ju1GOofwEQY-dACr2WC8fzryGYRz-uyKbXQiLyElcz4Ks2evUfiq7JbuRxkbKqJQ',
                'accepted' => false,
            ],
        ],
        'clientId' => 'app',
        'issuer' => 'https://zitadel.example.com',
        'jwks' => [
            'keys' => [
                [
                    'use' => 'sig',
                    'kty' => 'RSA',
                    'kid' => 'rsa-1',
                    'alg' => 'RS256',
                    'n' => 'nf7y-_42UTIBM4EsjFew0fAJaHSI0zBXZoQVJI7jA73YHN_n3PwTE4y-I0qbNwW4fskPVMd_E5CYYvewjo5bMekwhMru-4Sr0UsSTB1KCTmJFaQj9iGwo1q1QK1J-78LjBx2pYfLEKoANiTqbeB5jctAJTXXrJR6dQ2G_Z9RidYGw95qoPOTf6aXOWI1LM7Runk0nYaB5c2SG1k3zAVNwNZzf1tSCF0HRenlMgPwCqyJ9SMZBptJQ7mmu__5IyfcdeHzd8ghiEDXUk0LORidBnBlP4DCm20uglhl1x9YDc_bC_1JDEvVzvicXtLbPKMCD0TFdtS_2rYFx5pnytiT6Q',
                    'e' => 'AQAB',
                ],
            ],
        ],
        'now' => 1800000000,
    ];

    private const string EVENT = 'http://schemas.openid.net/event/backchannel-logout';

    private ZitadelMemoryStore $store;

    /** @param \Closure(self): void $case */
    #[DataProvider('startAndFinishCases')]
    public function testStartAndFinish(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function startAndFinishCases(): iterable
    {
        yield 'goes to the end session endpoint' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertSame('/logout', $redirect->location->getPath());
            self::assertIsString($query['state'] ?? null);
        }];
        yield 'sends the ID token' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertSame($login->session->tokens->idToken?->reveal(), $query['id_token_hint'] ?? null);
        }];
        yield 'names the callback' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertSame('https://app.example.com/auth/logout/callback', $query['post_logout_redirect_uri'] ?? null);
        }];
        yield 'ends the session' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertNull($t->store->read($login->session->id));
        }];
        yield 'revokes the tokens' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertSame(['refresh-1', 'access-1'], $t->revoked());
        }];
        yield 'removes the cookie' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertSame(0, $redirect->cookies[0]->maxAge);
        }];
        yield 'returns to the asked page' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            self::assertIsString($query['state'] ?? null);
            $back = $auth->logout->finish($t->request($redirect->cookies, ['state' => $query['state']]));

            self::assertSame('/goodbye', $back->location->toString());
        }];
        yield 'refuses another state' => [static function (self $t): void {
            $auth = $t->stored();
            $login = $t->logIn($auth);
            $redirect = $auth->logout->start($t->request($login->cookies), new ZitadelLogoutStartOptions('/goodbye', revokeTokens: true));
            parse_str((string) $redirect->location->getRawQuery(), $query);

            $t->expectException(ZitadelCallbackInvalidException::class);
            $auth->logout->finish($t->request($redirect->cookies, ['state' => 'x']));
        }];
    }

    public function testRevocationSkipsAResourceWithoutAToken(): void
    {
        $auth = $this->stored();
        $login = $this->logIn($auth);
        $asked = $login->session->withResource(new ZitadelResourceUrl('https://payroll.example.com'), null);
        self::assertNotSame([], $auth->sessions->save($asked));
        self::assertCount(1, $auth->sessions->load($this->request($login->cookies))->resources ?? []);

        $auth->logout->start($this->request($login->cookies), new ZitadelLogoutStartOptions(revokeTokens: true));

        self::assertSame(['refresh-1', 'access-1'], $this->revoked());
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('startWithoutSessionAndForeignReturnCases')]
    public function testStartWithoutSessionAndForeignReturn(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function startWithoutSessionAndForeignReturnCases(): iterable
    {
        yield 'drops a foreign return address' => [static function (self $t): void {
            $redirect = $t->auth()->logout->start($t->request(), new ZitadelLogoutStartOptions('https://evil.example.com'));

            self::assertSame('/', $redirect->location->toString());
            self::assertSame([], $redirect->cookies);
        }];
        yield 'keeps the tokens by default' => [static function (self $t): void {
            self::assertFalse(new ZitadelLogoutStartOptions()->revokeTokens);
        }];
        yield 'refuses a callback that it did not start' => [static function (self $t): void {
            $t->expectException(ZitadelCallbackInvalidException::class);
            $t->auth()->logout->finish($t->request(query: ['state' => 'x']));
        }];
    }

    /** @param \Closure(self): void $case */
    #[DataProvider('backChannelCases')]
    public function testBackChannel(\Closure $case): void
    {
        $case($this);
    }

    /** @return iterable<string, array{\Closure(self): void}> */
    public static function backChannelCases(): iterable
    {
        yield 'an access token' => [static function (self $t): void {
            $token = $t->issuer->sign(['aud' => 'https://api', 'sub' => 'u'], $t->clock->now()->getTimestamp());

            self::assertSame(400, $t->receiver()->receive($t->post($token))->getStatusCode());
        }];
        yield 'nonsense' => [static function (self $t): void {
            self::assertSame(400, $t->receiver()->receive($t->post('nonsense'))->getStatusCode());
        }];
        yield 'a nonce' => [static function (self $t): void {
            $receiver = $t->receiver();

            self::assertSame(400, $receiver->receive($t->message(['nonce' => 'n']))->getStatusCode());
            self::assertNotNull($t->store->read(new ZitadelSessionId('local')));
        }];
        yield 'no event' => [static function (self $t): void {
            $receiver = $t->receiver();

            $response = $receiver->receive($t->message(['events' => []]));
            self::assertSame(400, $response->getStatusCode());
            self::assertSame('', (string) $response->getBody());
            self::assertSame(400, $receiver->receive($t->message(['events' => [self::EVENT => []]]))->getStatusCode());
            self::assertNotNull($t->store->read(new ZitadelSessionId('local')));
        }];
        yield 'another audience' => [static function (self $t): void {
            $receiver = $t->receiver();

            self::assertSame(400, $receiver->receive($t->message(['aud' => 'other']))->getStatusCode());
            self::assertNotNull($t->store->read(new ZitadelSessionId('local')));
        }];
        yield 'no id' => [static function (self $t): void {
            $receiver = $t->receiver();

            self::assertSame(400, $receiver->receive($t->message(['jti' => null]))->getStatusCode());
            self::assertNotNull($t->store->read(new ZitadelSessionId('local')));
        }];
        yield 'no subject' => [static function (self $t): void {
            $receiver = $t->receiver();

            self::assertSame(400, $receiver->receive($t->message(['sid' => null]))->getStatusCode());
            self::assertNotNull($t->store->read(new ZitadelSessionId('local')));
        }];
        yield 'a message ends the session' => [static function (self $t): void {
            $receiver = $t->receiver();

            self::assertSame(200, $receiver->receive($t->message([]))->getStatusCode());
            self::assertNull($t->store->read(new ZitadelSessionId('local')));
        }];
        yield 'a message counts once' => [static function (self $t): void {
            $receiver = $t->receiver();
            $message = $t->message([]);
            $receiver->receive($message);

            self::assertSame(400, $receiver->receive($message)->getStatusCode());
        }];
        yield 'a message is accepted only once, also with a long life' => [static function (self $t): void {
            $receiver = $t->receiver();
            $message = $t->message(['exp' => $t->clock->now()->getTimestamp() + 3 * 86_400]);
            self::assertSame(200, $receiver->receive($message)->getStatusCode());
            $t->clock->advance(2 * 86_400);

            self::assertSame(400, $receiver->receive($message)->getStatusCode());
        }];
        yield 'a store that fails gives 503 and the message counts later' => [static function (self $t): void {
            $receiver = $t->receiver();
            $failing = new ZitadelBackChannelReceiver(
                $t->auth()->services,
                new ZitadelKeySet(new ZitadelDiscovery($t->issuer->issuer, $t->http(), $t->cache), $t->http(), $t->cache),
                new class implements ZitadelSessionIndexInterface {
                    #[\Override]
                    public function deleteByUser(ZitadelUserId $id): void
                    {
                        throw new \RuntimeException('down');
                    }

                    #[\Override]
                    public function deleteByServerSession(ZitadelServerSessionId $id): void
                    {
                        throw new \RuntimeException('down');
                    }
                },
                $t->issuer->issuer,
                new ZitadelClientId(self::CLIENT),
                ZitadelStandardAlgorithms::all(),
            );
            $message = $t->message([]);

            self::assertSame(503, $failing->receive($message)->getStatusCode());
            self::assertSame(200, $receiver->receive($message)->getStatusCode());
        }];
        yield 'of two deliveries at one time, one is accepted' => [static function (self $t): void {
            $message = $t->message([]);
            $index = new class implements ZitadelSessionIndexInterface {
                /** @var (\Closure(): int)|null */
                public ?\Closure $meanwhile = null;

                public ?int $second = null;

                #[\Override]
                public function deleteByUser(ZitadelUserId $id): void {}

                #[\Override]
                public function deleteByServerSession(ZitadelServerSessionId $id): void
                {
                    $again = $this->meanwhile;
                    $this->meanwhile = null;
                    if ($again !== null) {
                        $this->second = $again();
                    }
                }
            };
            $receiver = new ZitadelBackChannelReceiver(
                $t->auth()->services,
                new ZitadelKeySet(new ZitadelDiscovery($t->issuer->issuer, $t->http(), $t->cache), $t->http(), $t->cache),
                $index,
                $t->issuer->issuer,
                new ZitadelClientId(self::CLIENT),
                ZitadelStandardAlgorithms::all(),
            );
            $index->meanwhile = static fn(): int => $receiver->receive($message)->getStatusCode();

            self::assertSame(400, $receiver->receive($message)->getStatusCode());
            self::assertSame(200, $index->second);
        }];
        yield 'only a POST' => [static function (self $t): void {
            self::assertSame(405, $t->receiver()->receive($t->request())->getStatusCode());
        }];
        yield 'only the named sessions end' => [static function (self $t): void {
            $t->receiver();
            foreach (['1' => 'a', '2' => 'b'] as $id => $server) {
                $t->store->create(new ZitadelUserSessionRecord(new ZitadelSessionId((string) $id), new ZitadelUserId('u'), 'd', PHP_INT_MAX, new ZitadelServerSessionId($server)));
            }
            new ZitadelLogoutTarget(new ZitadelUserId('u'), new ZitadelServerSessionId('a'))->end($t->store);

            self::assertNull($t->store->read(new ZitadelSessionId('1')));
            self::assertNotNull($t->store->read(new ZitadelSessionId('2')));
        }];
        yield 'a target names somebody' => [static function (self $t): void {
            $t->expectException(ZitadelTokenInvalidException::class);
            new ZitadelLogoutTarget();
        }];
    }

    public function testBackChannelNeedsAnIndex(): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        $this->auth()->logout->backChannel();
    }

    /** @return iterable<string, array{string}> */
    public static function shared(): iterable
    {
        foreach (self::LOGOUT['cases'] as $case) {
            yield $case['name'] => [$case['name']];
        }
    }

    #[DataProvider('shared')]
    public function testLogoutVectors(string $name): void
    {
        foreach (self::LOGOUT['cases'] as $case) {
            if ($case['name'] !== $name) {
                continue;
            }
            $issuer = new ZitadelIssuer(self::LOGOUT['issuer']);
            $clock = new ZitadelFixedClock(new \DateTimeImmutable('@' . self::LOGOUT['now']));
            $http = ZitadelHttp::from(new ZitadelScriptedTransport(static fn(): Response => new Response()), $this->factory);
            $cache = new ZitadelMemoryCache(clock: $clock);
            $services = new ZitadelServices($http, $clock, new \Random\Engine\Secure(), $cache, new ZitadelFileLocker(), new NullLogger());
            $keys = new ZitadelKeySet(
                new ZitadelDiscovery($issuer, $http, $cache),
                $http,
                $cache,
                [],
                array_map(
                    ZitadelPublicKey::fromJwk(...),
                    self::LOGOUT['jwks']['keys'],
                ),
            );
            $receiver = new ZitadelBackChannelReceiver($services, $keys, new ZitadelMemoryStore(), $issuer, new ZitadelClientId(self::LOGOUT['clientId']), ZitadelStandardAlgorithms::all());

            self::assertSame($case['accepted'] === true ? 200 : 400, $receiver->receive($this->post($case['token']))->getStatusCode());
        }
    }

    private function stored(): ZitadelAuth
    {
        $this->store = new ZitadelMemoryStore();
        $config = $this->config();
        self::assertNotNull($config->lifetime);
        $source = new ZitadelStoredSession($this->store, new \Zitadel\Auth\Credential\ZitadelSealer($config->secrets), $config->lifetime, $this->clock, true);

        return $this->auth(new ZitadelAuthOptions(sessionSource: $source, clock: $this->clock));
    }

    /** @return list<string> */
    private function revoked(): array
    {
        $tokens = [];
        foreach ($this->issuer->requests as $request) {
            if ($request->getUri()->getPath() === '/revoke') {
                parse_str((string) $request->getBody(), $form);
                $tokens[] = is_string($form['token'] ?? null) ? $form['token'] : '';
            }
        }

        return $tokens;
    }

    private function receiver(): ZitadelBackChannelReceiver
    {
        $this->store = new ZitadelMemoryStore();
        $this->store->create(new ZitadelUserSessionRecord(new ZitadelSessionId('local'), new ZitadelUserId('u'), 'd', PHP_INT_MAX, new ZitadelServerSessionId('sid-1')));
        $keys = new ZitadelKeySet(new ZitadelDiscovery($this->issuer->issuer, $this->http(), $this->cache), $this->http(), $this->cache);

        return new ZitadelBackChannelReceiver($this->auth()->services, $keys, $this->store, $this->issuer->issuer, new ZitadelClientId(self::CLIENT), ZitadelStandardAlgorithms::all());
    }

    /** @param array<string, mixed> $claims */
    private function message(array $claims): ServerRequestInterface
    {
        return $this->post($this->issuer->sign(
            [...['aud' => self::CLIENT, 'jti' => 'j1', 'sid' => 'sid-1', 'events' => [self::EVENT => new \stdClass()]], ...$claims],
            $this->clock->now()->getTimestamp(),
            'logout+jwt',
        ));
    }

    private function post(string $token): ServerRequestInterface
    {
        return new ServerRequest('POST', 'https://app.example.com/auth/backchannel-logout')
            ->withParsedBody(['logout_token' => $token]);
    }

    public function testAHostedLogoutClearsTheCookieWhenTheServerIsDown(): void
    {
        $this->override = static fn(): ResponseInterface => self::json(500, []);
        $redirect = $this->hostedAuth()->logout->start($this->browse('POST', '/auth/logout', [self::OWN => 'live', self::SHARED => 'live']));

        self::assertSame('/', $redirect->location->toRawString());
        self::assertSame([self::OWN], array_map(static fn(ZitadelCookie $c): string => $c->name, $redirect->cookies));
    }

    public function testLogoutOnlyReturnsToThisSite(): void
    {
        // A form of another origin cannot log the user out.
        foreach (['https://evil.example.com' => 403, 'http://app.example.com' => 403, 'https://APP.example.com:443' => 303] as $origin => $status) {
            $form = $this->request(method: 'POST', path: '/auth/logout')->withHeader('Origin', $origin);
            self::assertSame($status, $this->auth()->routes()->handle($form)->getStatusCode(), $origin);
        }
        $values = [
            '/orders?page=2' => '/orders?page=2', '/' => '/', '//evil.example.com' => '/',
            '/\\evil.example.com' => '/', '/%2F%2Fevil.example.com' => '/', '/%5Cevil.example.com' => '/',
            'https://evil.example.com/a' => '/', 'javascript:alert(1)' => '/', 'orders' => '/',
            'https://app.example.com/orders' => '/orders',
        ];
        foreach ($values as $value => $wanted) {
            $redirect = $this->auth()->logout->start($this->request(), new ZitadelLogoutStartOptions($value));

            self::assertSame($wanted, $redirect->location->toString(), $value);
        }
    }
}
