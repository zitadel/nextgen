<?php

declare(strict_types=1);

namespace Zitadel\Auth\Mcp;

/**
 * The COAZ mapping of one entry, for its `_meta`.
 */
final readonly class ZitadelCoaz implements \JsonSerializable
{
    public const string KEY = 'net.openid.authzen/coaz-mcp';

    public function __construct(public ZitadelCoazEvaluation $evaluation) {}

    /** @return array<string, mixed> */
    #[\Override]
    public function jsonSerialize(): array
    {
        return ['evaluation' => $this->evaluation->jsonSerialize()];
    }
}
