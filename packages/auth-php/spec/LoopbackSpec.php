<?php

declare(strict_types=1);

use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
use Zitadel\Auth\Failure\ZitadelLoginRefusedException;
use Zitadel\Auth\Failure\ZitadelLoginRequiredException;
use Zitadel\Auth\Grant\ZitadelTokenSet;
use Zitadel\Auth\Login\ZitadelLoginStartOptions;
use Zitadel\Auth\Login\ZitadelLoopbackLogin;
use Zitadel\Auth\Spec\SpecFixture;

/**
 * Logs a command-line tool in. The browser gets the answer of the server and sends it, changed by
 * `$change`, to the listener of the tool.
 *
 * @param (\Closure(string): string)|null $change
 */
function zitadelLoopback(?\Closure $change = null): ZitadelTokenSet
{
    $app = SpecFixture::start(clientSecret: null, web: false);
    $browser = new \ArrayObject();

    return new ZitadelLoopbackLogin($app->auth->login)->login(
        static function (\Uri\Rfc3986\Uri $address) use ($change, $browser): void {
            $answer = SpecFixture::follow($address->toString());
            $answer = $change === null ? $answer : $change($answer);
            $connection = stream_socket_client('tcp://127.0.0.1:' . parse_url($answer, PHP_URL_PORT));
            if ($connection === false) {
                throw new \RuntimeException('The listener does not answer.');
            }
            fwrite($connection, 'GET ' . parse_url($answer, PHP_URL_PATH) . '?' . parse_url($answer, PHP_URL_QUERY) . " HTTP/1.1\r\n\r\n");
            $browser->append($connection);
        },
        new ZitadelLoginStartOptions(),
        new \DateInterval('PT10S'),
    );
}

it('logs a command-line tool in through the browser', function (): void {
    $tokens = zitadelLoopback();

    expect($tokens->accessToken->reveal())->toStartWith('eyJ');
});

it('refuses an answer with another state', function (): void {
    expect(SpecFixture::watch(fn() => zitadelLoopback(static fn(string $a): string => (string) preg_replace('/state=[^&]*/', 'state=forged', $a))))
        ->toThrow(ZitadelCallbackInvalidException::class);
});

it('reports a login that the server refused', function (): void {
    expect(SpecFixture::watch(fn() => zitadelLoopback(static fn(string $a): string => (string) preg_replace('/code=[^&]*/', 'error=access_denied', $a))))
        ->toThrow(ZitadelLoginRefusedException::class);
});

it('gives up when no answer arrives', function (): void {
    $app = SpecFixture::start(clientSecret: null, web: false);
    $login = new ZitadelLoopbackLogin($app->auth->login);

    expect(SpecFixture::watch(fn() => $login->login(static function (): void {}, new ZitadelLoginStartOptions(), new \DateInterval('PT1S'))))
        ->toThrow(ZitadelLoginRequiredException::class);
});
