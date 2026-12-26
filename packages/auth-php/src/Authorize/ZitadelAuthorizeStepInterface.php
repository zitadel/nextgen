<?php

declare(strict_types=1);

namespace Zitadel\Auth\Authorize;

/**
 * One part of a login: it adds to the request, and it checks the answer.
 */
interface ZitadelAuthorizeStepInterface
{
    public function prepare(ZitadelAuthorizeRequest $request): ZitadelAuthorizeRequest;

    public function accept(ZitadelAuthorizeAnswer $answer): ZitadelAuthorizeAnswer;
}
