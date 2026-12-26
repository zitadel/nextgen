<?php

declare(strict_types=1);

namespace Zitadel\Auth\Internal;

use OpenTelemetry\API\Globals;
use OpenTelemetry\API\Trace\StatusCode;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * The one way to OpenTelemetry. Without `open-telemetry/api` it only runs the job. Spans never
 * carry an exception message, because it can name an account.
 *
 * @internal
 */
final readonly class Telemetry
{
    private const string SCOPE = 'zitadel/auth';

    /**
     * Runs the job inside a span and records its duration.
     *
     * @template T
     * @param non-empty-string $name
     * @param array<non-empty-string, string|int|bool> $attributes
     * @param \Closure(\Closure(non-empty-string, string|int|bool): void): T $job gets a function that adds attributes
     * @return T
     */
    public static function span(string $name, array $attributes, \Closure $job): mixed
    {
        if (!class_exists(Globals::class)) {
            return $job(static function (string $key, string|int|bool $value): void {});
        }
        $span = Globals::tracerProvider()->getTracer(self::SCOPE)->spanBuilder($name)->setAttributes($attributes)->startSpan();
        $scope = $span->activate();
        $start = hrtime(true);
        $measured = [ZitadelAttributes::OPERATION => $name];
        try {
            return $job(static function (string $key, string|int|bool $value) use ($span): void {
                $span->setAttribute($key, $value);
            });
        } catch (\Throwable $e) {
            if ($e instanceof ZitadelAuthException) {
                $span->setAttribute(ZitadelAttributes::ERROR_CODE, $e->errorCode->value);
                $measured[ZitadelAttributes::ERROR_CODE] = $e->errorCode->value;
            }
            $span->setStatus(StatusCode::STATUS_ERROR);
            throw $e;
        } finally {
            $scope->detach();
            $span->end();
            Globals::meterProvider()->getMeter(self::SCOPE)
                ->createHistogram(ZitadelAttributes::METRIC_DURATION, 's')
                ->record((hrtime(true) - $start) / 1e9, $measured);
        }
    }

    /** One lookup in the cache, by the kind in the key, such as `keys`. */
    public static function lookup(string $kind, bool $hit): void
    {
        self::count(ZitadelAttributes::METRIC_CACHE_LOOKUPS, [
            ZitadelAttributes::CACHE_KIND => $kind,
            ZitadelAttributes::CACHE_RESULT => $hit ? 'hit' : 'miss',
        ]);
    }

    /**
     * @param non-empty-string $metric
     * @param array<non-empty-string, string> $attributes
     */
    public static function count(string $metric, array $attributes = []): void
    {
        if (class_exists(Globals::class)) {
            Globals::meterProvider()->getMeter(self::SCOPE)->createCounter($metric)->add(1, $attributes);
        }
    }
}
