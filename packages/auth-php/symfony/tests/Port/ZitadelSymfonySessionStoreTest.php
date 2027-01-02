<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Tests\Port;

use Symfony\Component\Cache\Adapter\AbstractAdapter;
use Symfony\Component\Cache\Adapter\ArrayAdapter;
use Symfony\Component\Lock\LockFactory;
use Symfony\Component\Lock\Store\InMemoryStore;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Identifier\ZitadelSessionId;
use Zitadel\Auth\Identifier\ZitadelUserId;
use Zitadel\Auth\Session\ZitadelSessionIndexInterface;
use Zitadel\Auth\Session\ZitadelUserSessionStoreInterface;
use Zitadel\Auth\Symfony\Port\ZitadelSymfonyLocker;
use Zitadel\Auth\Symfony\Port\ZitadelSymfonySessionStore;
use Zitadel\Auth\Testkit\ZitadelSessionIndexContract;

final class ZitadelSymfonySessionStoreTest extends ZitadelSessionIndexContract
{
    #[\Override]
    protected function createIndex(): ZitadelUserSessionStoreInterface&ZitadelSessionIndexInterface
    {
        return new ZitadelSymfonySessionStore(new ArrayAdapter(), new ZitadelSymfonyLocker(new LockFactory(new InMemoryStore())));
    }

    public function testDoesNotReportALogoutWhileTheCacheIsDown(): void
    {
        $pool = new class extends AbstractAdapter {
            public function __construct()
            {
                parent::__construct();
            }

            /** @param array<array-key, mixed> $ids
             * @return iterable<mixed> */
            protected function doFetch(array $ids): iterable
            {
                throw new \RuntimeException('down');
            }

            protected function doHave(string $id): bool
            {
                throw new \RuntimeException('down');
            }

            protected function doClear(string $namespace): bool
            {
                return false;
            }

            /** @param array<array-key, mixed> $ids */
            protected function doDelete(array $ids): bool
            {
                throw new \RuntimeException('down');
            }

            /** @param array<array-key, mixed> $values
             * @return array<mixed>|bool */
            protected function doSave(array $values, int $lifetime): array|bool
            {
                return false;
            }
        };
        $store = new ZitadelSymfonySessionStore($pool, new ZitadelSymfonyLocker(new LockFactory(new InMemoryStore())));
        $failed = 0;
        foreach ([
            static fn() => $store->delete(new ZitadelSessionId('s')),
            static fn() => $store->deleteByUser(new ZitadelUserId('ada')),
        ] as $end) {
            try {
                $end();
            } catch (ZitadelStoreUnavailableException) {
                $failed++;
            }
        }

        self::assertSame(2, $failed);
    }
}
