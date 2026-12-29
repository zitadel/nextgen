package com.zitadel.auth.logout

import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.config.ZitadelLifetime
import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelIdToken
import com.zitadel.auth.credential.ZitadelPublicCredential
import com.zitadel.auth.credential.ZitadelRefreshToken
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelTokenClient
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelSessionId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.jose.ZitadelKeySet
import com.zitadel.auth.jose.ZitadelPemSigner
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.metadata.ZitadelServerMetadata
import com.zitadel.auth.port.ZitadelAddOutcome
import com.zitadel.auth.port.ZitadelCache
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.port.ZitadelMemoryCache
import com.zitadel.auth.port.ZitadelQuota
import com.zitadel.auth.port.ZitadelServices
import com.zitadel.auth.session.ZitadelHostedSession
import com.zitadel.auth.session.ZitadelMemoryStore
import com.zitadel.auth.session.ZitadelSessionIndex
import com.zitadel.auth.session.ZitadelSessions
import com.zitadel.auth.session.ZitadelStoredSession
import com.zitadel.auth.session.ZitadelUserSession
import com.zitadel.auth.session.ZitadelUserSessionSource
import java.io.IOException
import java.net.URI
import java.security.KeyPairGenerator
import java.security.spec.ECGenParameterSpec
import java.time.Duration
import java.time.Instant
import java.util.Base64
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertTrue

private const val ISSUER = "https://id.example.com"

private const val EVENT = "http://schemas.openid.net/event/backchannel-logout"

private const val LOGOUT =
    "{\"cases\":[{\"name\":\"by session\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9" +
        "nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm" +
        "5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leG" +
        "FtcGxlLmNvbSIsImp0aSI6ImEiLCJzaWQiOiJzMSJ9.RTHbjq1B0HPReio4ytoRDGGOvxSskpwvefxOPUe44wf93agdRN5BbglCv" +
        "mjAtpdb8QsCKPUQNskZCnu2ItbscFOVdCH02umnfm9ZoAEbllIudvu2X8lGuFVkBSwVz79U4v7vR5tkU8nVNLzJ1IV-AKivUXpci" +
        "QSyqC18ZLMRjxdCWK10eZDYWRdGlZuAuuaGnUu1-1PGsgr2IsgvSTuDHeKXAxtl03UN1-OlKopm44x9KeWftFrElHU7sm89AgvWC" +
        "NSJVtKxC6dXfy_VMXht2otIprCMS6QfcBaWrqT6rD61LxpFppBSvg73yo4H-vo0kQtbN8rCjPWHG_g6a9Fcdw\",\"accepted\"" +
        ":true},{\"name\":\"by user, type JWT\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiS" +
        "ldUIn0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb" +
        "2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlL" +
        "mNvbSIsImp0aSI6ImIiLCJzdWIiOiJhZGEifQ.V4JmqHmeQjh6W7QMCZinsSqsZYUyc9JV2-zXTMg3_L7hXZ2aUQBFTuDVGpg3Lr" +
        "cymHTe1Gy7sZIU5DShNZe-fgoe18WPzuN0Yv500b9hqRUF2zfEfJaSukYi_N_7lmM8y-vO0mMP_zEgi0NKJTYAkRoHSJyBR_85GB" +
        "3fD9QR49p5DE7ZBJivgC-4zDosYumeQs87lkDxr0a--50j2q84pegTNGua2NAhykXBxJo30bcukso9GBOfKyVw9_vFGiuwuIvdUe" +
        "bre6dp4RWzYHO8jkRtOkJECiRJVnkUbYOcQSf9FAgzG3z_43DAurEqn5sSYDtsVf663Z2IkDQS8wRC3A\",\"accepted\":true" +
        "},{\"name\":\"no event\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ" +
        "9.eyJhdWQiOiJhcHAiLCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW" +
        "1wbGUuY29tIiwianRpIjoiYyIsInNpZCI6InMxIn0.aIxmOMgTq5K0VCozfLBe-OkgkNPXrkPASl0nY9vlZ9gu5-Zx9cOVYuOfQe" +
        "oCR7ylpkX2SE0EV4yTO-ZmPzwqSscnbuK0iVCoOTcAkyOBnTP5cinIBm8UXYVerOOEoeSXliiLMsV6EYZ5wVUynS1Ok2Z-dNGRSi" +
        "AeIbATQDmiUTUkvxbbGP3hwxCGMTXCGsnlblRGiwNT1aQp1mC55XVKY9-2eR3_t-Fkk16MFepx2S5MdbU2g7epY68irV91wyUvGB" +
        "Y3erwkI2TpzYWzU4l989CUoryAwxnoDPiVQSZ4-u5sBurwRHYvJr3obNuXsyoeSHl5vtaUpF7gaBA5rHWrhQ\",\"accepted\":" +
        "false},{\"name\":\"with nonce\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0" +
        "K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1" +
        "sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGx" +
        "lLmNvbSIsImp0aSI6ImQiLCJub25jZSI6Im4iLCJzaWQiOiJzMSJ9.HyEJX9SCDq4yhPtsTIVOqoEWw-wa4EhU0EsKnYJCSuPupM" +
        "qiUDNR0jXZyycG_c0rTt3apBI7LZ5K1obr9MxomWuITgn8rklsllWLmN5aIdIkMZjITmRi_5ExIRcEe4JqpyrXQUdGQMj5sipcPE" +
        "Bberqpm1wGnuZe54HR5K6yvxXxak4WUdBVHIRrWQt7QginuzvXzB_TMqq7S6Ftt6zIH8z9vCsYc1o9qSfu4EKPegeg9_23Hy2KO8" +
        "SSMFysFKE_eNs-NKyptz57IsMeDHKf738DtaCIq6s_R8BaTB-aaDkxYev03ysOAHwta_EaJEMTXIMpHfKY6bebAOpXb013HQ\"," +
        "\"accepted\":false},{\"name\":\"wrong audience\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiw" +
        "idHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJvdGhlciIsImV2ZW50cyI6eyJodHRwOi8vc2NoZW1hcy5vcGVuaWQubmV0L2V2ZW" +
        "50L2JhY2tjaGFubmVsLWxvZ291dCI6e319LCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly" +
        "96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiZSIsInNpZCI6InMxIn0.I-Ghm7aR4kWidOUlIvJwydrViKGSpriCJfCiGZ1mVZ" +
        "o5nIdRUJ1rZg-u5BHcXhJH_Eya2NpYotKGyQHYB6Hztz7CYPH1eMMZUCWD3xzPLmzrcn3yLDV8wCVMdLb9QyTpuIn02YBqWUQjqd" +
        "nCbAsIgjtgbWttFD77YFqiXJKTHXv2Ah2qO5bfIwsc-AoeIp9MfSuvWlGAhoys0yLQ47tMQ3wJDUXcHzfqtIldplAGfI3zy3kn7_" +
        "FdN1oD51VlR5TgEkpiqDm4zry80Y6-WKbnPyYPHbVphfGtfIgBSmKZEjD1dwGTVI9USMtuU38eWlyngPC1kxj2103C0E4QwfLVXQ" +
        "\",\"accepted\":false},{\"name\":\"wrong issuer\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIi" +
        "widHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVud" +
        "C9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZ" +
        "XZpbC5leGFtcGxlLmNvbSIsImp0aSI6ImYiLCJzaWQiOiJzMSJ9.clydkLoJWL-_DEXBQZ_24AJS-KZFpi343EwmPogEQDXlBHtQ" +
        "dboGKQJ6slCu5xJq2WYU8_Q_X6E2eD4c92wkCezB6u85jCcYwSSwuic-ZYMF2YOmg_xAoK9kc0-YYNr6DuqYSi-MIBLnTBfWEAB4" +
        "58MsM1kjV3qWFJj31l4ZW8sw816-xUes_f_vO8ypOpCM-5MnKUe4GQEn_7MisN_cDk8w1gxSGLm3BLbxvksnDxOZFmGQ5sCoRTGl" +
        "c3LY7J30Y7zx-n-t51nCgV-EtM6wIwJhVB8_lNa8sbSPONLt7qWgA8dtxYR1qefSmM0tziMMnDcnjS5iBdYxmCngbcT9vw\",\"a" +
        "ccepted\":false},{\"name\":\"expired\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoib" +
        "G9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hh" +
        "bm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTYzMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5l" +
        "eGFtcGxlLmNvbSIsImp0aSI6ImciLCJzaWQiOiJzMSJ9.L0C6TWhY5iGs2K8Catd3B6g6KBo5JIkbSeVLVJdDGZOGcqWOtpUFCKQ" +
        "-bNMrSwoy_UijwLp0RxK8I1tiwul6daiRoDeEj8FPY016QUb3EOCy-7uonz4asq_JXLSsn5Q4Sabn05jrqmuayoI4cYYcwaweoCM" +
        "rqz1bIQGr8MV8tJWBQ22M2oDGf1hglNmvOZj5IJroTmvDYwuvIwrSWsMq7GgNHppjeYrbTv7snAugq39f6eYOZG5nFRyyU5oEaGl" +
        "ZyACU4UVX-ryfZU1bdprbsMFOuboJ3y1V-5B3aIBnBC6lJArpnXa01EjeF94jDiFkCiZcLxsXgBuvOOsfWKAHJg\",\"accepted" +
        "\":false},{\"name\":\"no token ID\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9n" +
        "b3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5" +
        "lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGF" +
        "tcGxlLmNvbSIsInNpZCI6InMxIn0.Ze1XbfiZEBccodCc7BeGomAng0o4flLv-A9BhkSqxUFzgn6YTJfpC97wPydz9B95Nn4LUOG" +
        "T0ZRyxQpRTpzEhrhF5DC-QzFsllTCCbNXd1BtZiVNXnmg6ksySF1jBWj22oFoFd01fOMGl6wRXC_wKhhFpES1ZBmrjto2oPc-TwP" +
        "D6AoW0IG5mMYcErxGIo6VKYwU-sJfCgqI5tktR4Na3IoB0lqBn9zP42sxKDhUvQ85m0e6Wctpy3Sv5JGUYKDLfWqjEMsXMU5ObNH" +
        "BGOwtc2Vb5gDQzyYicV-O8Z5CKgv-gmR4xYG1Og9ib1mBj4nqqUTT0XYspQu4CgXNtFRfpQ\",\"accepted\":false},{\"nam" +
        "e\":\"no user and no session\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K" +
        "2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1s" +
        "b2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxl" +
        "LmNvbSIsImp0aSI6ImgifQ.gvgS2FPIsW9-UywMx-E3ZaqE2ICGANOhMhHOh5BKPHNIdiqF7H1bwAl77od44LI8M-_dkBevWdRL5" +
        "KKLBTKroVT6ciWnphdDNbdDJYNdFiQse02_O9J3BZ6Mq4sBWuvYpcinaeO8YPLB4dcWoF78lkpNdJCiKScV2sLxVFr9sEECij2lJ" +
        "qCgkfxdLAWvvXz_CcdWN1C1OschaBLYWHqNao-UXZeP1q38MXbz5jQlQ8Bck06Ea68lR04NrzLX5XxO16hRjVYV3av17SnUbh5wO" +
        "DcJ2Hq65dXOiZV-jkKApybjlJZTZZOBjKrAqmKpsum_pKjD2aFye96tgmwkMg0v3A\",\"accepted\":false},{\"name\":\"" +
        "access token type\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQi" +
        "OiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwi" +
        "ZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6" +
        "ImkiLCJzaWQiOiJzMSJ9.iCnt7jkTrk0Sgviat4SxU4Ewe2i7HxgjS5V53sYVcEwFMiUMbrOVLXeGdXwg-MSq9fCFQ8Qku08QydW" +
        "eytMLWXSJyroKcJkl9ddMxkI7JrTY5AY16HFAEUwMSxShTkUsYE8IeYfpPCkiibE8MVEu-W5ufjoXIIFqWh1y2R8PAy0D1FZ5c15" +
        "kYngK5LLNQZIjfH_i5Cw-z76UJ0e4W3wiVX5z0FflnzZshSy03DUyPqzDMEbB2ljJVwe56GC59ZvR9BaQBxb6vRdYTBEnBLZ_a-Q" +
        "rh1NClfQk8MnC8BjlFHaIk0_iNkQGJzKtj6X70KHPwPoSDT7RAAWQKjERw_QFfg\",\"accepted\":false},{\"name\":\"wr" +
        "ong key\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhc" +
        "HAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwI" +
        "joxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImsiL" +
        "CJzaWQiOiJzMSJ9.ClqV9bu5QwXiqGAWSrLWo9QEnyxF1ra8ZjF2ypd8Hdk2p4l58yjs95ZcFzxivwreQpcG8d3IlZyXlDDB1VMA" +
        "wfRmM1Ykzg0iTnigtUbkEr_e5Za9uLUyjuVu6kHC3bTQD8pXUs4pFa9jlwLZEHUYaV52R-Z1Rvg0C-9qye-0yJdNSbbgRr5GqrwQ" +
        "4mmaTRy8WBTRaCAj46k-UnIXnkTXJpedDm07zsVoFplBdt_9yV4krp3mGC3EilhsKc8APpvQUAdVzPlpgQ_K-RVkScU6j8Ju1GOo" +
        "fwEQY-dACr2WC8fzryGYRz-uyKbXQiLyElcz4Ks2evUfiq7JbuRxkbKqJQ\",\"accepted\":false}],\"clientId\":\"app" +
        "\",\"issuer\":\"https://zitadel.example.com\",\"jwks\":{\"keys\":[{\"use\":\"sig\",\"kty\":\"RSA\"," +
        "\"kid\":\"rsa-1\",\"alg\":\"RS256\",\"n\":\"nf7y-_42UTIBM4EsjFew0fAJaHSI0zBXZoQVJI7jA73YHN_n3PwTE4y-" +
        "I0qbNwW4fskPVMd_E5CYYvewjo5bMekwhMru-4Sr0UsSTB1KCTmJFaQj9iGwo1q1QK1J-78LjBx2pYfLEKoANiTqbeB5jctAJTXX" +
        "rJR6dQ2G_Z9RidYGw95qoPOTf6aXOWI1LM7Runk0nYaB5c2SG1k3zAVNwNZzf1tSCF0HRenlMgPwCqyJ9SMZBptJQ7mmu__5Iyfc" +
        "deHzd8ghiEDXUk0LORidBnBlP4DCm20uglhl1x9YDc_bC_1JDEvVzvicXtLbPKMCD0TFdtS_2rYFx5pnytiT6Q\",\"e\":\"AQA" +
        "B\"}]},\"now\":1800000000}"

private class LogoutClock(epochSecond: Long) : ZitadelClock {
    private var current: Instant = Instant.ofEpochSecond(epochSecond)

    override fun now(): Instant = current

    fun advance(by: Duration) {
        current = current.plus(by)
    }
}

private class FakeServer : ZitadelHttp {
    private val answers = mutableMapOf<String, ZitadelHttpResponse>()
    private val sent = mutableListOf<ZitadelHttpRequest>()

    override fun send(request: ZitadelHttpRequest, timeout: Duration): ZitadelHttpResponse {
        sent.add(request)
        return answers[request.url.path] ?: ZitadelHttpResponse.of(404)
    }

    fun answer(path: String, status: Int, body: String) {
        answers[path] = ZitadelHttpResponse.json(status, body)
    }

    fun requests(): List<ZitadelHttpRequest> = sent.toList()
}

private class FailOnce(private val inner: ZitadelSessionIndex) : ZitadelSessionIndex {
    private var failing = true

    override fun deleteByUser(id: com.zitadel.auth.identifier.ZitadelUserId) {
        if (failing) {
            failing = false
            throw IllegalStateException("down")
        }
        inner.deleteByUser(id)
    }

    override fun deleteByServerSession(id: com.zitadel.auth.identifier.ZitadelServerSessionId) {
        if (failing) {
            failing = false
            throw IllegalStateException("down")
        }
        inner.deleteByServerSession(id)
    }
}

private fun ecPem(): String {
    val pair =
        KeyPairGenerator.getInstance("EC")
            .apply { initialize(ECGenParameterSpec("secp256r1")) }
            .generateKeyPair()
    val body = Base64.getMimeEncoder(64, "\n".toByteArray()).encodeToString(pair.private.encoded)
    return "-----BEGIN PRIVATE KEY-----\n" + body + "\n-----END PRIVATE KEY-----\n"
}

private fun back(state: String?, cookie: String?): ZitadelHttpRequest {
    val request =
        ZitadelHttpRequest.get("https://app.example.com/auth/logout/callback?state=" + state)
    return if (cookie == null) request else request.withHeader("cookie", cookie)
}

private fun message(token: String): ZitadelHttpRequest =
    ZitadelHttpRequest.of("POST", "https://app.example.com/auth/backchannel-logout")
        .withHeader("content-type", "application/x-www-form-urlencoded")
        .withBody("logout_token=" + token)

private fun stateOf(location: String): String? =
    Params.parse(URI.create(location).rawQuery).get("state")

private fun code(run: () -> Unit): ZitadelErrorCode =
    assertFailsWith<ZitadelAuthException> { run() }.code()

class LogoutTest {
    private val clock = LogoutClock(10_000L)
    private val signer = ZitadelPemSigner(ecPem(), "ES256", null)
    private val server = FakeServer()
    private val store = ZitadelMemoryStore()
    private val secret = "0123456789abcdef0123456789abcdef"
    private val config: ZitadelAuthConfig =
        ZitadelAuthConfig.builder()
            .issuer(ISSUER)
            .clientId("app")
            .redirectUrl("https://app.example.com/auth/callback")
            .secrets(secret)
            .lifetime(3600L, 86400L)
            .build()
    private val sealer = ZitadelSealer(listOf(ZitadelSecret.of(secret)))
    private val lifetime = ZitadelLifetime(3600L, 86400L)
    private val source = ZitadelStoredSession(store, sealer, lifetime, clock, true)
    private val services: ZitadelServices =
        ZitadelServices.builder()
            .http(server)
            .clock(clock)
            .cache(ZitadelMemoryCache(1000, clock))
            .build()
    private val metadata =
        ZitadelServerMetadata(
            ISSUER,
            ISSUER + "/authorize",
            ISSUER + "/token",
            null,
            null,
            ISSUER + "/revoke",
            ISSUER + "/logout",
            null,
            true,
            false,
            null,
        )
    private val cookie: String

    init {
        server.answer("/revoke", 200, "{}")
        cookie = source.save(session(null, emptyMap())).first().split(";")[0]
    }

    private fun session(
        refresh: String?,
        resources: Map<ZitadelResourceUrl, ZitadelTokenSet>,
    ): ZitadelUserSession =
        ZitadelUserSession.builder()
            .id("s1")
            .userId("ada")
            .serverSessionId("server-session-1")
            .tokens(
                ZitadelTokenSet(
                    ZitadelAccessToken.of("fake-access-token"),
                    null,
                    refresh?.let { ZitadelRefreshToken.of(it) },
                    ZitadelIdToken.of("id-token"),
                    emptyList(),
                ),
            )
            .resourceTokens(resources)
            .createdAt(clock.now())
            .lastUsed(clock.now())
            .clock(clock)
            .build()

    private fun stored(): Boolean = store.read(ZitadelSessionId.of("s1")) != null

    private fun request(): ZitadelHttpRequest =
        ZitadelHttpRequest.get("https://app.example.com/logout").withHeader("cookie", cookie)

    private fun logout(
        settings: ZitadelAuthConfig = config,
        services: ZitadelServices = this.services,
        source: ZitadelUserSessionSource = this.source,
        index: ZitadelSessionIndex? = store,
        metadata: ZitadelServerMetadata = this.metadata,
        keys: () -> (String?) -> List<ZitadelPublicKey> = {
            { _: String? -> listOf(signer.publicKey) }
        },
    ): ZitadelLogout =
        ZitadelLogout(
            ZitadelLogout.Parts(
                settings,
                services,
                { metadata },
                keys,
                null,
                ZitadelSessions(source, null, clock, null, null, 10L),
                sealer,
                ZitadelTokenClient(
                    { metadata },
                    ZitadelPublicCredential(ZitadelClientId.of("app")),
                    services,
                    ZitadelClientId.of("app"),
                ),
                index,
                null,
            ),
        )

    private fun post(changes: Map<String, Any?>, type: String): Int {
        val claims =
            linkedMapOf<String, Any?>(
                "iss" to ISSUER,
                "sub" to "ada",
                "aud" to "app",
                "sid" to "server-session-1",
                "jti" to "1",
                "iat" to 10_000L,
                "exp" to 10_600L,
                "events" to mapOf(EVENT to emptyMap<String, Any?>()),
            )
        for ((key, value) in changes) {
            if (value == "") {
                claims.remove(key)
            } else {
                claims[key] = value
            }
        }
        val token = ZitadelJwt(clock).sign(claims, signer, mapOf("typ" to type))
        return logout().backChannel().receive(message(token)).status
    }

    private fun tokenFor(claims: Map<String, Any?>, header: Map<String, Any?>): String =
        ZitadelJwt(clock).sign(claims, signer, header)

    @Test
    fun startAndFinish() {
        assertEquals(ZitadelErrorCode.CALLBACK_INVALID, code { logout().finish(back("x", null)) })
        assertFailsWith<ZitadelAuthException> {
            logout().finish(back("x", "__Host-zitadel-logout=x./bye"))
        }
        val redirect = logout().start(request(), ZitadelLogoutStartOptions("/bye.html", false))
        val location = URI.create(redirect.location)
        assertEquals("/logout", location.path)
        val params = Params.parse(location.rawQuery)
        assertEquals(
            "https://app.example.com/auth/logout/callback",
            params.get("post_logout_redirect_uri"),
        )
        assertEquals("id-token", params.get("id_token_hint"))
        assertFalse(stored())
        assertTrue(redirect.cookies[0].contains("Max-Age=0"))
        val finished =
            logout().finish(back(stateOf(redirect.location), redirect.cookies[1].split(";")[0]))
        assertEquals("/bye.html", finished.location)
    }

    @Test
    fun revocationSkipsAResourceWithoutAToken() {
        source.save(
            session(
                "refresh",
                mapOf(
                    ZitadelResourceUrl.of("https://orders.example.com") to
                        ZitadelTokenSet(
                            ZitadelAccessToken.of("orders-token"),
                            null,
                            null,
                            null,
                            emptyList(),
                        ),
                ),
            ),
        )
        logout().start(request(), ZitadelLogoutStartOptions(null, true))
        val revoked =
            server
                .requests()
                .filter { it.url.path == "/revoke" }
                .map { Params.parse(it.text()).get("token") }
        assertEquals(listOf("refresh", "fake-access-token", "orders-token"), revoked)
        val again = source.save(session(null, emptyMap())).first().split(";")[0]
        server.answer("/revoke", 500, "{}")
        val repeat =
            ZitadelHttpRequest.get("https://app.example.com/logout").withHeader("cookie", again)
        logout().start(repeat, ZitadelLogoutStartOptions(null, true))
        assertFalse(stored())
    }

    @Test
    fun startWithoutSessionAndForeignReturn() {
        val bare = ZitadelHttpRequest.get("https://app.example.com/")
        val redirect = logout().start(bare, ZitadelLogoutStartOptions("/bye", false))
        assertEquals("/bye", redirect.location)
        assertTrue(redirect.cookies.isEmpty())
        val away = ZitadelLogoutStartOptions("https://evil.example.com", false)
        assertEquals("/", logout().start(bare, away).location)
    }

    @Test
    fun logoutOnlyReturnsToThisSite() {
        val bare = ZitadelHttpRequest.get("https://app.example.com/logout")
        val cases =
            listOf(
                "/orders?page=2" to "/orders?page=2",
                "/" to "/",
                "//evil.example.com" to "/",
                "/\\evil.example.com" to "/",
                "/%2F%2Fevil.example.com" to "/",
                "/%5Cevil.example.com" to "/",
                "https://evil.example.com/a" to "/",
                "javascript:alert(1)" to "/",
                "orders" to "/",
            )
        for ((value, want) in cases) {
            assertEquals(
                want,
                logout().start(bare, ZitadelLogoutStartOptions(value, false)).location,
                value,
            )
        }
    }

    @Test
    fun backChannel() {
        assertEquals(400, post(mapOf("nonce" to "n"), "logout+jwt"))
        assertEquals(400, post(mapOf("events" to emptyMap<String, Any?>()), "logout+jwt"))
        assertEquals(400, post(mapOf("jti" to ""), "logout+jwt"))
        assertEquals(400, post(mapOf("sid" to "", "sub" to ""), "logout+jwt"))
        assertEquals(400, post(mapOf("aud" to "x"), "logout+jwt"))
        assertEquals(400, post(mapOf("padding" to "a".repeat(1 shl 20)), "logout+jwt"))
        assertEquals(400, logout().backChannel().receive(message("nonsense")).status)
        assertEquals(
            405,
            logout()
                .backChannel()
                .receive(ZitadelHttpRequest.get("https://app.example.com/auth/backchannel-logout"))
                .status,
        )
        assertTrue(stored())
        assertEquals(200, post(emptyMap(), "JWT"))
        assertFalse(stored())
        assertEquals(400, post(emptyMap(), "JWT"))
        assertEquals(200, post(mapOf("jti" to "2"), "logout+jwt"))
    }

    @Test
    fun backChannelTypeIsOptional() {
        val claims =
            linkedMapOf<String, Any?>(
                "iss" to ISSUER,
                "sub" to "ada",
                "aud" to "app",
                "jti" to "9",
                "iat" to 10_000L,
                "exp" to 10_600L,
                "events" to mapOf(EVENT to emptyMap<String, Any?>()),
            )
        val receiver = logout().backChannel()
        val wrong = tokenFor(claims, mapOf("typ" to "at+jwt"))
        assertEquals(400, receiver.receive(message(wrong)).status)
        val upper = tokenFor(claims, mapOf("typ" to "application/LOGOUT+JWT"))
        assertEquals(200, receiver.receive(message(upper)).status)
        val other = LinkedHashMap(claims)
        other["jti"] = "10"
        assertEquals(400, receiver.receive(message(tokenFor(other, mapOf("typ" to null)))).status)
    }

    @Test
    fun backChannelCanBeSentAgainAfterAFailedDelete() {
        val other = logout(index = FailOnce(store))
        val token =
            tokenFor(
                linkedMapOf<String, Any?>(
                    "iss" to ISSUER,
                    "sub" to "ada",
                    "aud" to "app",
                    "jti" to "1",
                    "iat" to 10_000L,
                    "exp" to 10_600L,
                    "events" to mapOf(EVENT to emptyMap<String, Any?>()),
                ),
                emptyMap(),
            )
        assertEquals(503, other.backChannel().receive(message(token)).status)
        clock.advance(Duration.ofSeconds(2))
        assertEquals(200, other.backChannel().receive(message(token)).status)
        assertFalse(stored())
    }

    @Test
    fun backChannelEventIsAnObject() {
        assertEquals(400, post(mapOf("events" to listOf(EVENT)), "logout+jwt"))
        assertEquals(400, post(mapOf("events" to mapOf(EVENT to "yes")), "logout+jwt"))
        assertTrue(stored())
    }

    @Test
    fun backChannelMarksTheMessageBeforeItEndsSessions() {
        val taken =
            object : ZitadelCache {
                override fun get(key: String): String? = null

                override fun put(key: String, value: String, lifeSeconds: Long) {}

                override fun addIfAbsent(key: String, lifeSeconds: Long): Boolean = false

                override fun addWithinLimit(
                    key: String,
                    lifeSeconds: Long,
                    quota: ZitadelQuota,
                ): ZitadelAddOutcome = ZitadelAddOutcome.PRESENT
            }
        val other =
            logout(
                services = ZitadelServices.builder().http(server).clock(clock).cache(taken).build(),
            )
        val token =
            tokenFor(
                linkedMapOf<String, Any?>(
                    "iss" to ISSUER,
                    "sub" to "ada",
                    "aud" to "app",
                    "jti" to "1",
                    "iat" to 10_000L,
                    "exp" to 10_600L,
                    "events" to mapOf(EVENT to emptyMap<String, Any?>()),
                ),
                emptyMap(),
            )
        assertEquals(400, other.backChannel().receive(message(token)).status)
        assertTrue(stored())
    }

    @Test
    fun theSameJtiFromTwoIssuersIsNotARepeat() {
        val otherIssuer = "https://other.example.com"
        val otherSigner = ZitadelPemSigner(ecPem(), "ES256", null)
        val cache = ZitadelMemoryCache(1000, clock)
        val events = mapOf(EVENT to emptyMap<String, Any?>())
        val first =
            logout(
                services = ZitadelServices.builder().http(server).clock(clock).cache(cache).build(),
            )
        val otherConfig =
            ZitadelAuthConfig.builder()
                .issuer(otherIssuer)
                .clientId("app")
                .redirectUrl("https://app.example.com/auth/callback")
                .secrets(secret)
                .lifetime(3600L, 86400L)
                .build()
        val otherMetadata =
            ZitadelServerMetadata(
                otherIssuer,
                null,
                otherIssuer + "/token",
                null,
                null,
                null,
                null,
                null,
                false,
                false,
                null,
            )
        val second =
            logout(
                settings = otherConfig,
                services = ZitadelServices.builder().http(server).clock(clock).cache(cache).build(),
                metadata = otherMetadata,
                keys = { { _: String? -> listOf(otherSigner.publicKey) } },
            )
        val fromFirst =
            ZitadelJwt(clock)
                .sign(
                    linkedMapOf<String, Any?>(
                        "iss" to ISSUER,
                        "sub" to "ada",
                        "aud" to "app",
                        "jti" to "7",
                        "iat" to 10_000L,
                        "exp" to 10_600L,
                        "events" to events,
                    ),
                    signer,
                    mapOf("typ" to "logout+jwt"),
                )
        val fromSecond =
            ZitadelJwt(clock)
                .sign(
                    linkedMapOf<String, Any?>(
                        "iss" to otherIssuer,
                        "sub" to "ada",
                        "aud" to "app",
                        "jti" to "7",
                        "iat" to 10_000L,
                        "exp" to 10_600L,
                        "events" to events,
                    ),
                    otherSigner,
                    mapOf("typ" to "logout+jwt"),
                )
        assertEquals(200, first.backChannel().receive(message(fromFirst)).status)
        assertEquals(200, second.backChannel().receive(message(fromSecond)).status)
    }

    @Test
    fun backChannelNeedsAnIndex() {
        val cookies = logout(index = null)
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, code { cookies.backChannel() })
    }

    @Test
    fun aHostedLogoutClearsTheCookieWhenTheServerIsDown() {
        val hostedConfig =
            ZitadelAuthConfig.builder()
                .issuer(ISSUER)
                .projectId("abc")
                .projectSecret("x")
                .defaultReturnTo("/bye")
                .build()
        val down = ZitadelHttp { _, _ -> throw IOException("down") }
        val hosted =
            ZitadelHostedSession(
                ZitadelProjectId.of("abc"),
                ZitadelSecret.of("x"),
                down,
                clock,
            )
        val redirect =
            logout(
                    settings = hostedConfig,
                    source = hosted,
                )
                .start(
                    ZitadelHttpRequest.of("POST", "https://app.example.com/auth/logout")
                        .withHeader("cookie", "__Host-zitadel_session_abc=tok"),
                    ZitadelLogoutStartOptions.none(),
                )
        assertEquals("/bye", redirect.location)
        assertEquals(
            listOf(
                "__Host-zitadel_session_abc=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure",
            ),
            redirect.cookies,
        )
    }

    @Test
    fun logoutVectors() {
        val file = Json.`object`(LOGOUT)
        val issuer = requireNotNull(Json.text(file["issuer"]))
        val now = (file["now"] as Number).toLong()
        for (one in Json.list(file["cases"])) {
            val case = Json.map(one)
            val vectorServer = FakeServer()
            vectorServer.answer("/keys", 200, Json.write(file["jwks"]))
            val vectorClock = LogoutClock(now)
            val vectorServices =
                ZitadelServices.builder()
                    .http(vectorServer)
                    .clock(vectorClock)
                    .cache(ZitadelMemoryCache(1000, vectorClock))
                    .build()
            val keySet = ZitadelKeySet(issuer + "/keys", vectorServices)
            val vectorConfig =
                ZitadelAuthConfig.builder()
                    .issuer(issuer)
                    .clientId(requireNotNull(Json.text(file["clientId"])))
                    .redirectUrl("https://app.example.com/auth/callback")
                    .secrets(secret)
                    .lifetime(3600L, 86400L)
                    .build()
            val vectorMetadata =
                ZitadelServerMetadata(
                    issuer,
                    null,
                    issuer + "/token",
                    issuer + "/keys",
                    null,
                    null,
                    null,
                    null,
                    false,
                    false,
                    null,
                )
            val vectorStore = ZitadelMemoryStore()
            val vectorSource =
                ZitadelStoredSession(vectorStore, sealer, lifetime, vectorClock, true)
            val vectorLogout =
                ZitadelLogout(
                    ZitadelLogout.Parts(
                        vectorConfig,
                        vectorServices,
                        { vectorMetadata },
                        { { kid: String? -> keySet.keys(kid) } },
                        null,
                        ZitadelSessions(vectorSource, null, vectorClock, null, null, 10L),
                        sealer,
                        ZitadelTokenClient(
                            { vectorMetadata },
                            ZitadelPublicCredential(ZitadelClientId.of("app")),
                            vectorServices,
                            ZitadelClientId.of("app"),
                        ),
                        vectorStore,
                        null,
                    ),
                )
            val response =
                vectorLogout
                    .backChannel()
                    .receive(
                        ZitadelHttpRequest.of(
                                "POST",
                                "https://app.example.com/auth/backchannel-logout",
                            )
                            .withHeader("content-type", "application/x-www-form-urlencoded")
                            .withBody("logout_token=" + requireNotNull(Json.text(case["token"]))),
                    )
            assertEquals(case["accepted"] == true, response.status == 200, Json.text(case["name"]))
        }
    }
}
