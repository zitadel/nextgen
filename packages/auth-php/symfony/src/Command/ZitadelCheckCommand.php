<?php

declare(strict_types=1);

namespace Zitadel\Auth\Symfony\Command;

use Symfony\Component\Console\Attribute\AsCommand;
use Symfony\Component\Console\Command\Command;
use Symfony\Component\Console\Input\InputInterface;
use Symfony\Component\Console\Output\OutputInterface;
use Symfony\Component\Console\Style\SymfonyStyle;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\ZitadelAuth;

/**
 * Checks the settings, so that a deploy pipeline fails before the first request does. It makes
 * no network call.
 */
#[AsCommand(name: 'zitadel:check', description: 'Check the Zitadel settings')]
final class ZitadelCheckCommand extends Command
{
    /** @param \Closure(): ZitadelAuth $auth */
    public function __construct(private readonly \Closure $auth)
    {
        parent::__construct();
    }

    #[\Override]
    protected function execute(InputInterface $input, OutputInterface $output): int
    {
        $io = new SymfonyStyle($input, $output);
        try {
            $auth = ($this->auth)();
        } catch (ZitadelAuthException $e) {
            $io->error($e->errorCode->value . ': ' . $e->getMessage());

            return self::FAILURE;
        }
        $io->success($auth->config->redirectUrl === null && !$auth->hosted
            ? 'The settings are valid. Web login is off, because redirect_url is not set.'
            : 'The settings are valid.');

        return self::SUCCESS;
    }
}
