<?php

declare(strict_types=1);

namespace Zitadel\Auth\Guard;

use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\StreamFactoryInterface;
use Zitadel\Auth\Failure\ZitadelChallenge;
use Zitadel\Auth\Failure\ZitadelErrorCode;
use Zitadel\Auth\Failure\ZitadelProblem;

/**
 * The request is refused.
 */
final readonly class ZitadelRefuse
{
    /** @param array<string, string> $headers */
    public function __construct(
        public int $status,
        public ZitadelErrorCode $errorCode,
        public ?ZitadelChallenge $challenge = null,
        public ?ZitadelProblem $problem = null,
        public array $headers = [],
        public ?\Throwable $previous = null,
    ) {}

    #[\NoDiscard]
    public function toResponse(ResponseFactoryInterface $responses, StreamFactoryInterface $streams): ResponseInterface
    {
        $response = $this->problem?->toResponse($responses, $streams)->withStatus($this->status) ?? $responses->createResponse($this->status);
        if ($this->challenge !== null) {
            $response = $response->withHeader('WWW-Authenticate', $this->challenge->toHeader());
        }
        foreach ($this->headers as $name => $value) {
            $response = $response->withHeader($name, $value);
        }

        return $response;
    }
}
