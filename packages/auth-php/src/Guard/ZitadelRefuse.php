<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\StreamFactoryInterface;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelProblem;
use Zitadel\Auth\Session\ZitadelCookie;

/**
 * The request is refused.
 */
final readonly class ZitadelRefuse
{
    /**
     * @param array<string, string|list<string>> $headers
     * @param list<ZitadelCookie> $cookies cookies to set on the response
     * @param list<ZitadelChallenge> $alternatives further challenges, after `challenge`
     */
    public function __construct(
        public int $status,
        public ZitadelErrorCode $errorCode,
        public ?ZitadelChallenge $challenge = null,
        public ?ZitadelProblem $problem = null,
        public array $headers = [],
        public ?\Throwable $previous = null,
        public array $cookies = [],
        public array $alternatives = [],
    ) {}

    #[\NoDiscard]
    public function toResponse(ResponseFactoryInterface $responses, StreamFactoryInterface $streams): ResponseInterface
    {
        // A refusal never reads as success.
        $status = $this->status < 400 ? 500 : $this->status;
        $response = $this->problem?->toResponse($responses, $streams)->withStatus($status) ?? $responses->createResponse($status);
        if ($this->challenge !== null) {
            $response = $response->withHeader('WWW-Authenticate', $this->challenge->toHeader());
        }
        foreach ($this->alternatives as $challenge) {
            $response = $response->withAddedHeader('WWW-Authenticate', $challenge->toHeader());
        }
        foreach ($this->headers as $name => $value) {
            $response = $response->withHeader($name, $value);
        }

        return ZitadelCookie::apply($this->cookies, $response->withHeader('Cache-Control', 'no-store'));
    }
}
