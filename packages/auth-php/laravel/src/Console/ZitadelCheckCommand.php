<?php

declare(strict_types=1);

namespace Zitadel\Auth\Laravel\Console;

use Illuminate\Console\Command;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\ZitadelAuth;

/**
 * Checks the settings, so that a deploy pipeline fails before the first request does. It makes
 * no network call.
 */
final class ZitadelCheckCommand extends Command
{
    /** @var string */
    protected $signature = 'zitadel:check';

    /** @var string */
    protected $description = 'Check the Zitadel settings';

    public function handle(): int
    {
        try {
            $auth = $this->laravel->make(ZitadelAuth::class);
        } catch (ZitadelAuthException $e) {
            $this->error($e->errorCode->value . ': ' . $e->getMessage());

            return self::FAILURE;
        }
        $this->info($auth->config->redirectUrl === null && !$auth->hosted
            ? 'The settings are valid. Web login is off, because ZITADEL_REDIRECT_URL is not set.'
            : 'The settings are valid.');

        return self::SUCCESS;
    }
}
