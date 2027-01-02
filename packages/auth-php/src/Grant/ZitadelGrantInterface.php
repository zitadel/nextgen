<?php

declare(strict_types=1);

namespace Zitadel\Auth\Grant;

/**
 * The form fields of one token request.
 */
interface ZitadelGrantInterface
{
    /** @return array<non-empty-string, string|list<string>> a list repeats the name */
    public function parameters(): array;
}
