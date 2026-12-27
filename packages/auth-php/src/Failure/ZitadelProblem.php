<?php

declare(strict_types=1);

namespace Zitadel\Auth\Failure;

use Psr\Http\Message\ResponseFactoryInterface;
use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\StreamFactoryInterface;

/**
 * An error body in the form of RFC 9457.
 */
final readonly class ZitadelProblem
{
    /** @param array<string, mixed> $extensions further members; they never replace a member above */
    public function __construct(
        public string $type,
        public string $title,
        public int $status,
        public ?string $detail = null,
        public ?ZitadelErrorCode $code = null,
        public array $extensions = [],
    ) {}

    /** Writes the problem as `application/problem+json`. */
    #[\NoDiscard]
    public function toResponse(ResponseFactoryInterface $responses, StreamFactoryInterface $streams): ResponseInterface
    {
        $body = ['type' => $this->type, 'title' => $this->title, 'status' => $this->status];
        if ($this->detail !== null) {
            $body['detail'] = $this->detail;
        }

        if ($this->code !== null) {
            $body['code'] = $this->code->value;
        }

        return $responses->createResponse($this->status)
            ->withHeader('Content-Type', 'application/problem+json')
            ->withHeader('Cache-Control', 'no-store')
            ->withBody($streams->createStream(json_encode($body + $this->extensions, JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES)));
    }
}
