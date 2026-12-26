<?php

declare(strict_types=1);

namespace Zitadel\Auth\Tests\Mcp;

use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\TestCase;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Mcp\ZitadelUrlQuestion;

final class ZitadelUrlQuestionTest extends TestCase
{
    #[DataProvider('bad')]
    public function testAllowsOnlyALocalPath(string $path): void
    {
        $this->expectException(ZitadelConfigInvalidException::class);

        new ZitadelUrlQuestion($path, 'm');
    }

    /** @return iterable<array{string}> */
    public static function bad(): iterable
    {
        yield ['//evil.test'];
        yield ['https://evil.test'];
        yield ['/a\\b'];
        yield ["/a\nb"];
        yield ['/a#b'];
    }
}
