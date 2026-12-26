<?php

declare(strict_types=1);

namespace Zitadel\Auth\Logout;

use Psr\Http\Message\ResponseInterface;
use Psr\Http\Message\ServerRequestInterface;

/**
 * The handler of one kind of logout message.
 */
interface ZitadelLogoutReceiverInterface
{
    public function receive(ServerRequestInterface $request): ResponseInterface;
}
