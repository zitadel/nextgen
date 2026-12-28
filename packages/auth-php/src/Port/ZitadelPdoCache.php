<?php

declare(strict_types=1);

namespace Zitadel\Auth\Port;

use Psr\Clock\ClockInterface;
use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelStoreUnavailableException;
use Zitadel\Auth\Internal\SystemClock;

/**
 * A cache in one database table, which several servers share. `addIfAbsent` is atomic, because it
 * is an insert on the primary key. `addWithinLimit` is one transaction, which first locks one row
 * of the owner. Create the table once:
 *
 *     CREATE TABLE zitadel_cache (cache_key VARCHAR(255) PRIMARY KEY, value TEXT NOT NULL, expires_at BIGINT NOT NULL, owner VARCHAR(255))
 *     CREATE INDEX zitadel_cache_expires_at ON zitadel_cache (expires_at)
 *     CREATE INDEX zitadel_cache_owner ON zitadel_cache (owner, expires_at)
 *
 * Delete old rows now and then: `DELETE FROM zitadel_cache WHERE expires_at <= <now>`. With an
 * index on `expires_at`, this reads only the old rows.
 */
final readonly class ZitadelPdoCache implements ZitadelCacheInterface
{
    public function __construct(
        private \PDO $pdo,
        private string $table = 'zitadel_cache',
        private ClockInterface $clock = new SystemClock(),
    ) {
        if (preg_match('/^[A-Za-z_][A-Za-z0-9_.]*$/D', $table) !== 1) {
            throw new ZitadelConfigInvalidException('table', 'is not a table name');
        }
        if ($pdo->getAttribute(\PDO::ATTR_ERRMODE) !== \PDO::ERRMODE_EXCEPTION) {
            throw new ZitadelConfigInvalidException('pdo', 'must throw exceptions on errors');
        }
    }

    #[\Override]
    public function get(string $key): ?string
    {
        $value = $this->run('SELECT value FROM %s WHERE cache_key = ? AND expires_at > ?', [$key, $this->now()])->fetchColumn();

        return is_string($value) ? $value : null;
    }

    #[\Override]
    public function put(string $key, string $value, int $lifeSeconds): void
    {
        $update = 'UPDATE %s SET value = ?, expires_at = ? WHERE cache_key = ?';
        $expires = $this->now() + $lifeSeconds;
        if ($this->run($update, [$value, $expires, $key])->rowCount() === 0 && !$this->insert($key, $value, $expires)) {
            $this->run($update, [$value, $expires, $key]);
        }
    }

    #[\Override]
    public function addIfAbsent(string $key, int $lifeSeconds): bool
    {
        $this->run('DELETE FROM %s WHERE cache_key = ? AND expires_at <= ?', [$key, $this->now()]);

        return $this->insert($key, '', $this->now() + $lifeSeconds);
    }

    #[\Override]
    public function addWithinLimit(string $key, int $lifeSeconds, ZitadelQuota $quota): ZitadelAddOutcome
    {
        $expires = $this->now() + $lifeSeconds;
        // The second turn is for a lock row that was deleted as old between its insert and its lock.
        for ($turn = 0; $turn < 2; $turn++) {
            // Outside of the transaction, because a refused insert ends one on some databases.
            $this->insert($quota->owner, '', $expires);
            $outcome = $this->locked($key, $expires, $quota);
            if ($outcome !== null) {
                return $outcome;
            }
        }
        throw new ZitadelStoreUnavailableException('The cache cannot be used.');
    }

    /** Null when the lock row of the owner is not there. */
    private function locked(string $key, int $expires, ZitadelQuota $quota): ?ZitadelAddOutcome
    {
        try {
            $this->pdo->beginTransaction();
            try {
                // A new value, so that every database counts the row as changed.
                $lock = $this->run('UPDATE %s SET value = ?, expires_at = ? WHERE cache_key = ?', [bin2hex(random_bytes(8)), $expires, $quota->owner]);
                $outcome = $lock->rowCount() === 0 ? null : $this->count($key, $expires, $quota);
                if ($outcome === ZitadelAddOutcome::Added) {
                    $this->pdo->commit();
                }

                return $outcome;
            } finally {
                if ($this->pdo->inTransaction()) {
                    $this->pdo->rollBack();
                }
            }
        } catch (\PDOException $e) {
            throw new ZitadelStoreUnavailableException('The cache cannot be used.', $e);
        }
    }

    private function count(string $key, int $expires, ZitadelQuota $quota): ZitadelAddOutcome
    {
        if ($this->get($key) !== null) {
            return ZitadelAddOutcome::Present;
        }
        $this->run('DELETE FROM %s WHERE owner = ? AND expires_at <= ?', [$quota->owner, $this->now()]);
        $this->run('DELETE FROM %s WHERE cache_key = ? AND expires_at <= ?', [$key, $this->now()]);
        $held = $this->run('SELECT COUNT(*) FROM %s WHERE owner = ? AND expires_at > ?', [$quota->owner, $this->now()])->fetchColumn();
        if ((int) $held >= $quota->limit) {
            return ZitadelAddOutcome::OverLimit;
        }

        return $this->insert($key, '', $expires, $quota->owner) ? ZitadelAddOutcome::Added : ZitadelAddOutcome::Present;
    }

    private function insert(string $key, string $value, int $expires, ?string $owner = null): bool
    {
        try {
            $this->run('INSERT INTO %s (cache_key, value, expires_at, owner) VALUES (?, ?, ?, ?)', [$key, $value, $expires, $owner]);
        } catch (ZitadelStoreUnavailableException $e) {
            $previous = $e->getPrevious();
            // Class 23 is a broken constraint: the row is already there.
            if ($previous instanceof \PDOException && str_starts_with((string) $previous->getCode(), '23')) {
                return false;
            }
            throw $e;
        }

        return true;
    }

    /** @param list<string|int|null> $values */
    private function run(string $sql, array $values): \PDOStatement
    {
        try {
            $statement = $this->pdo->prepare(sprintf($sql, $this->table));
            $statement->execute($values);

            return $statement;
        } catch (\PDOException $e) {
            throw new ZitadelStoreUnavailableException('The cache cannot be used.', $e);
        }
    }

    private function now(): int
    {
        return $this->clock->now()->getTimestamp();
    }
}
