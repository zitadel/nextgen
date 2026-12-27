<?php

declare(strict_types=1);

namespace Zitadel\Auth\Login;

use Zitadel\Auth\Failure\ZitadelCallbackInvalidException;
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
     * @throws ZitadelTryAgainException when no answer arrives in time
     * @throws ZitadelCallbackInvalidException when the answer has another state
     */
    public function login(\Closure $open, ZitadelLoginStartOptions $request, \DateInterval $timeout): ZitadelTokenSet
    {
        $server = @stream_socket_server('tcp://127.0.0.1:0');
        if ($server === false) {
            throw new ZitadelServerUnavailableException('No local port can be opened.');
        }
        try {
            $redirectUrl = 'http://' . (string) stream_socket_get_name($server, false) . '/callback';
            [$address, $attempt] = $this->login->authorize($request, $redirectUrl);
            $open($address);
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
                    if (preg_match('#^GET /callback\?(\S*) HTTP/#', $line, $match) !== 1) {
                        fwrite($connection, "HTTP/1.1 404 Not Found\r\nConnection: close\r\nContent-Length: 0\r\n\r\n");
                        continue;
                    }
                    fwrite($connection, "HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Type: text/plain\r\nContent-Length: "
                        . strlen(self::PAGE) . "\r\n\r\n" . self::PAGE);
                    parse_str($match[1], $query);
                    $state = $query['state'] ?? null;
                    if (!is_string($state) || !hash_equals($attempt->state, $state)) {
                        throw new ZitadelCallbackInvalidException('The answer has another state.');
                    }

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
