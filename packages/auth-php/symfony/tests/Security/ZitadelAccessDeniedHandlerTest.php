<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Security;

use PHPUnit\Framework\TestCase;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\Security\Core\Exception\AccessDeniedException;
use Zitadel\Auth\Symfony\Security\ZitadelAccessDeniedHandler;
use Zitadel\Auth\Symfony\Tests\Fixtures;
use Zitadel\Auth\Symfony\Tests\Kernel;

final class ZitadelAccessDeniedHandlerTest extends TestCase
{
    public function testLeavesOtherDenialsToSymfony(): void
    {
        $kernel = Fixtures::kernel(new Kernel());
        $handler = Fixtures::service($kernel, 'zitadel.access_denied_handler');
        self::assertInstanceOf(ZitadelAccessDeniedHandler::class, $handler);
        $denied = new AccessDeniedException();
        $denied->setAttributes(['ROLE_ADMIN', 'zitadel.role:admin']);

        // Without a caller there is nothing to judge.
        self::assertNull($handler->handle(new Request(), $denied));
    }
}
