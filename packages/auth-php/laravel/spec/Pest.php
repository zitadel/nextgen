<?php

declare(strict_types=1);

/*
 * One mock login server for the whole run. Its settings are those of the other libraries, plus
 * one token mapping that signs a logout message.
 */

const ZITADEL_MOCK_IMAGE = 'ghcr.io/zitadel/mock-oauth2-server:8.1.0-zitadel.5';

/** @param list<string> $command */
function zitadelRun(array $command): string
{
    $process = proc_open($command, [1 => ['pipe', 'w'], 2 => ['pipe', 'w']], $pipes);
    if (!is_resource($process)) {
        throw new RuntimeException('The command did not start.');
    }
    $out = (string) stream_get_contents($pipes[1]);
    $error = (string) stream_get_contents($pipes[2]);
    if (proc_close($process) !== 0) {
        throw new RuntimeException(implode(' ', $command) . ': ' . $error);
    }

    return trim($out);
}

function zitadelMockSettings(): string
{
    $source = (string) file_get_contents(__DIR__ . '/../../../auth-testdata/navikt/config.json');
    $config = json_decode($source, false, 32, JSON_THROW_ON_ERROR);
    if (!$config instanceof stdClass || !is_array($config->tokenCallbacks)) {
        throw new RuntimeException('The settings of the mock server cannot be read.');
    }
    $config->tokenCallbacks[] = [
        'issuerId' => 'logout',
        'tokenExpiry' => 120,
        'requestMappings' => [[
            'requestParam' => 'scope',
            'match' => 'logout',
            'typeHeader' => 'logout+jwt',
            'claims' => [
                'sub' => 'ada',
                'aud' => ['test-client'],
                'events' => ['http://schemas.openid.net/event/backchannel-logout' => new stdClass()],
            ],
        ], [
            'requestParam' => 'grant_type',
            'match' => '*',
            'typeHeader' => 'at+jwt',
            'claims' => ['sub' => 'ada', 'aud' => ['test-client']],
        ]],
    ];
    $path = dirname(__DIR__) . '/build/mock-config.json';
    if (!is_dir(dirname($path))) {
        mkdir(dirname($path), 0o755, true);
    }
    file_put_contents($path, json_encode($config, JSON_THROW_ON_ERROR));

    return $path;
}

function zitadelStartMock(): void
{
    $settings = zitadelMockSettings();
    $container = zitadelRun([
        'docker', 'run', '--detach', '--rm', '--publish', '127.0.0.1::8080',
        '--env', 'JSON_CONFIG_PATH=/config.json', '--volume', $settings . ':/config.json:ro', ZITADEL_MOCK_IMAGE,
    ]);
    register_shutdown_function(static function () use ($container): void {
        zitadelRun(['docker', 'rm', '--force', $container]);
    });
    $server = 'http://' . explode("\n", zitadelRun(['docker', 'port', $container, '8080/tcp']))[0];
    $discovery = $server . '/zitadel/.well-known/openid-configuration';
    for ($attempt = 0; $attempt < 240; $attempt++) {
        if (@file_get_contents($discovery) !== false) {
            putenv('ZITADEL_SPEC_SERVER=' . $server);

            return;
        }
        usleep(500_000);
    }
    throw new RuntimeException('The mock server did not answer.');
}

zitadelStartMock();
