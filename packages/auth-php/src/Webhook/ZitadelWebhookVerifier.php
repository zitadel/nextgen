<?php

declare(strict_types=1);

namespace Zitadel\Auth\Webhook;

use Psr\Clock\ClockInterface;
use Psr\Http\Message\ServerRequestInterface;
use Zitadel\Auth\Credential\ZitadelSecret;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelTokenExpiredException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Failure\ZitadelWebhookInvalidException;
use Zitadel\Auth\Internal\Base64Url;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Jose\ZitadelDecrypterInterface;
use Zitadel\Auth\Jose\ZitadelJwt;
use Zitadel\Auth\Jose\ZitadelKeySet;
use Zitadel\Auth\Jose\ZitadelStandardAlgorithms;
use Zitadel\Auth\Port\ZitadelCacheInterface;
use Zitadel\Auth\Proof\ZitadelReplayGuard;

/**
 * Makes sure that a webhook call comes from ZITADEL, by the `ZITADEL-Signature` header. With a
 * decrypter it also opens an encrypted body (RFC 7516) and checks the signed token inside.
 */
final readonly class ZitadelWebhookVerifier
{
    private const string HEADER = 'ZITADEL-Signature';
    private const int MAX_BYTES = 1_048_576;

    /**
     * @param ZitadelCacheInterface $replay remembers each message, so it is accepted once; all servers
     *                                     must share it
     * @param ZitadelDecrypterInterface|null $decrypter opens encrypted bodies, and refuses a body
     *                                                  that is not encrypted; it needs `$issuerKeys`
     * @param ZitadelKeySet|null $issuerKeys check the signed token inside an encrypted body, such as
     *                                       `$auth->keys`
     */
    public function __construct(
        private ZitadelSecret $signingKey,
        private ClockInterface $clock,
        private ZitadelCacheInterface $replay,
        private int $toleranceSeconds = 300,
        private ?ZitadelDecrypterInterface $decrypter = null,
        private ?ZitadelKeySet $issuerKeys = null,
    ) {
        if (($decrypter === null) !== ($issuerKeys === null)) {
            throw new ZitadelConfigInvalidException('decrypter', 'and `issuerKeys` belong together');
        }
        if ($toleranceSeconds < 1) {
            throw new ZitadelConfigInvalidException('toleranceSeconds', 'must be positive');
        }
    }

    /**
     * @return string the body, or the claims of the token inside an encrypted body; a JSON object
     * @throws ZitadelWebhookInvalidException when the signature, the time or the body is wrong
     */
    public function verify(ServerRequestInterface $request): string
    {
        $stream = $request->getBody();
        if ($stream->isSeekable()) {
            $stream->rewind();
        }
        $body = '';
        while (!$stream->eof() && strlen($body) <= self::MAX_BYTES) {
            $body .= $stream->read(8192);
        }
        $time = null;
        $signatures = [];
        foreach (explode(',', $request->getHeaderLine(self::HEADER)) as $part) {
            [$name, $value] = [...explode('=', trim($part), 2), ''];
            if ($name === 't' && preg_match('/^[0-9]{1,12}$/D', $value) === 1) {
                $time = $value;
            } elseif ($name === 'v1') {
                $signatures[] = $value;
            }
        }
        if ($time === null || strlen($body) > self::MAX_BYTES) {
            throw new ZitadelWebhookInvalidException('The webhook call is not signed or too long.');
        }
        $want = hash_hmac('sha256', $time . '.' . $body, $this->signingKey->reveal());
        if (!array_any($signatures, static fn(string $got): bool => hash_equals($want, strtolower($got)))) {
            throw new ZitadelWebhookInvalidException('The signature of the webhook call is wrong.');
        }
        if (abs($this->clock->now()->getTimestamp() - (int) $time) > $this->toleranceSeconds) {
            throw new ZitadelWebhookInvalidException('The webhook call is too old or from the future.');
        }
        // With a decrypter only an encrypted body is taken, also when the signature holds.
        if ($this->decrypter === null && Json::object($body) === null) {
            throw new ZitadelWebhookInvalidException('The webhook body is not a JSON object.');
        }
        // The header is not signed, so the replay value is made of the signed data.
        if (
            !new ZitadelReplayGuard($this->replay)->first(
                'webhook',
                Base64Url::encode(hash('sha256', $time . '.' . $body, true)),
                2 * $this->toleranceSeconds + 1,
            )
        ) {
            throw new ZitadelWebhookInvalidException('The webhook call was received before.');
        }

        return $this->decrypter === null ? $body : $this->open($body);
    }

    /** The caller does not learn why an encrypted body is refused. */
    private function open(string $body): string
    {
        \assert($this->decrypter !== null && $this->issuerKeys !== null);

        // White space around the body is not part of a compact token.
        if (trim($body) !== $body) {
            throw new ZitadelWebhookInvalidException('The encrypted webhook body cannot be opened.');
        }
        try {
            $plain = $this->decrypter->decrypt($body);
            $token = ZitadelJwt::parse($plain);
            $algorithms = ZitadelStandardAlgorithms::all();
            $token->accepted($algorithms);
            $token->verifyAny($this->issuerKeys->keys($token->keyId(), $token->algorithm()), $algorithms);
            $token->validateTimes($this->clock->now()->getTimestamp());
        } catch (ZitadelTokenInvalidException|ZitadelTokenExpiredException $refused) {
            throw new ZitadelWebhookInvalidException('The encrypted webhook body cannot be opened.', $refused);
        }

        // Read again as objects, so that an empty object does not become a list.
        $payload = json_decode((string) Base64Url::decode(explode('.', $plain)[1] ?? ''));

        return json_encode($payload, JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES);
    }
}
