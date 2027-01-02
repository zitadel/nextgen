<?php

declare(strict_types=1);

namespace Zitadel\Auth\Authorize;

use Zitadel\Auth\Identifier\ZitadelResourceUrl;

/**
 * Names the APIs that the tokens are for (RFC 8707).
 */
final readonly class ZitadelResourceStep implements ZitadelAuthorizeStepInterface
{
    /** @var list<string> */
    private array $resources;

    public function __construct(ZitadelResourceUrl ...$resources)
    {
        $this->resources = array_values(array_map(static fn(ZitadelResourceUrl $r): string => $r->value, $resources));
    }

    #[\Override]
    public function prepare(ZitadelAuthorizeRequest $request): ZitadelAuthorizeRequest
    {
        return match (count($this->resources)) {
            0 => $request,
            1 => $request->withParameter('resource', $this->resources[0]),
            default => $request->withParameter('resource', $this->resources),
        };
    }

    #[\Override]
    public function accept(ZitadelAuthorizeAnswer $answer): ZitadelAuthorizeAnswer
    {
        return $answer;
    }
}
