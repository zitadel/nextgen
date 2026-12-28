<?php

declare(strict_types=1);

namespace Zitadel\Auth\Login;

use Zitadel\Auth\Failure\ZitadelLoginRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Failure\ZitadelTryAgainException;
use Zitadel\Auth\Grant\ZitadelTokenSet;

/**
 * Login for a command-line tool through the browser (RFC 8252): a one-time listener on
 * `127.0.0.1` receives the answer. The tool stores the tokens itself.
 */
final readonly class ZitadelLoopbackLogin
{
    private const string PAGE = 'The login is complete. You can close this window.';

    public function __construct(private ZitadelLogin $login) {}

    /**
     * @param \Closure(\Uri\Rfc3986\Uri): void $open opens the address in a browser
     * @param \DateInterval|null $timeout how long to wait for the answer, 5 minutes by default
     * @throws ZitadelTryAgainException when no answer arrives in time
     * @throws ZitadelLoginRefusedException when the address cannot be opened
     */
    public function login(\Closure $open, ZitadelLoginStartOptions $request, ?\DateInterval $timeout = null): ZitadelTokenSet
    {
        $timeout ??= new \DateInterval('PT5M');
        $server = @stream_socket_server('tcp://127.0.0.1:0');
        if ($server === false) {
            throw new ZitadelServerUnavailableException('No local port can be opened.');
        }
        try {
            $redirectUrl = 'http://' . (string) stream_socket_get_name($server, false) . '/callback';
            [$address, $attempt] = $this->login->authorize($request, $redirectUrl);
            try {
                $open($address);
            } catch (\Throwable $e) {
                throw new ZitadelLoginRefusedException('The address cannot be opened.', $e);
            }
            $deadline = microtime(true) + new \DateTimeImmutable('@0')->add($timeout)->getTimestamp();
            while (($left = $deadline - microtime(true)) > 0) {
                $connection = @stream_socket_accept($server, $left);
                if ($connection === false) {
                    break;
                }
                try {
                    stream_set_timeout($connection, 2);
                    $line = (string) fgets($connection, 8192);
                    // A browser also asks for other files, such as an icon.
                    // A browser also asks for other files, such as an icon, and an answer with another
                    // state is not the one of this login.
                    $query = [];
                    if (preg_match('#^GET /callback\?(\S*) HTTP/#', $line, $match) === 1) {
                        parse_str($match[1], $query);
                    }
                    $state = $query['state'] ?? null;
                    if (!is_string($state) || !hash_equals($attempt->state, $state)) {
                        fwrite($connection, "HTTP/1.1 404 Not Found\r\nConnection: close\r\nContent-Length: 0\r\n\r\n");
                        continue;
                    }
                    fwrite($connection, "HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Type: text/plain\r\nContent-Length: "
                        . strlen(self::PAGE) . "\r\n\r\n" . self::PAGE);

                    return $this->login->redeem($query, $attempt, $redirectUrl)[0];
                } finally {
                    fclose($connection);
                }
            }
            throw new ZitadelTryAgainException('No answer arrived in time.');
        } finally {
            fclose($server);
        }
    }
}
