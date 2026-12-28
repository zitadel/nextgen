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
    /**
     * @param string|null $type left out of the body when unset, which RFC 9457 reads as `about:blank`
     * @param array<string, mixed> $extensions further members; they never replace a member above
     * @throws ZitadelConfigInvalidException when the status is outside 400 to 599
     */
    public function __construct(
        public ?string $type,
        public string $title,
        public int $status,
        public ?string $detail = null,
        public ?string $instance = null,
        public array $extensions = [],
    ) {
        if ($status < 400 || $status > 599) {
            throw new ZitadelConfigInvalidException('status', 'must be from 400 to 599');
        }
    }

    /** Writes the problem as `application/problem+json`. */
    #[\NoDiscard]
    public function toResponse(ResponseFactoryInterface $responses, StreamFactoryInterface $streams): ResponseInterface
    {
        $members = [
            'type' => $this->type === '' ? null : $this->type,
            'title' => $this->title,
            'status' => $this->status,
            'detail' => $this->detail,
            'instance' => $this->instance,
        ];
        $body = array_filter(
            array_replace($this->extensions, $members),
            static fn(mixed $value, int|string $name): bool => $value !== null || !array_key_exists($name, $members),
            ARRAY_FILTER_USE_BOTH,
        );

        return $responses->createResponse($this->status)
            ->withHeader('Content-Type', 'application/problem+json')
            ->withBody($streams->createStream(json_encode($body, JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE)));
    }
}
