<?php

declare(strict_types=1);

namespace Zitadel\Auth\Session;

use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelServerUnavailableException;
use Zitadel\Auth\Identifier\ZitadelIssuer;
use Zitadel\Auth\Identifier\ZitadelProjectId;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\Transport;
use Zitadel\Auth\Port\ZitadelHttpClient;

/**
 * Reads the own data of the signed-in user of the hosted mode. Each method is one call to ZITADEL
 * with the session token, and returns the JSON document of the answer. A `project_id` in the query
 * names the project of the path, else it is the project of the application. The other entries are
 * sent as the query.
 *
 * Every method throws `ZitadelServerRefusedException` when ZITADEL refuses, and
 * `ZitadelServerUnavailableException` when it does not answer.
 */
final readonly class ZitadelMe
{
    public function __construct(
        private ZitadelHttpClient $http,
        private ZitadelIssuer $server,
        private ZitadelProjectId $projectId,
        private ZitadelAccessToken $token,
    ) {}

    /**
     * The own user.
     *
     * @param array<string, string> $query
     * @return array<array-key, mixed>
     * @throws ZitadelServerRefusedException|ZitadelServerUnavailableException
     */
    public function profile(array $query = []): array
    {
        return $this->read('users/me', true, $query);
    }

    /**
     * Describes the fields of the own user.
     *
     * @param array<string, string> $query
     * @return array<array-key, mixed>
     * @throws ZitadelServerRefusedException|ZitadelServerUnavailableException
     */
    public function userSchema(array $query = []): array
    {
        return $this->read('users/me/schema', true, $query);
    }

    /**
     * The current session.
     *
     * @param array<string, string> $query
     * @return array<array-key, mixed>
     * @throws ZitadelServerRefusedException|ZitadelServerUnavailableException
     */
    public function sessionDetails(array $query = []): array
    {
        return $this->read('sessions/me', true, $query);
    }

    /**
     * The own sessions.
     *
     * @param array<string, string> $query
     * @return array<array-key, mixed>
     * @throws ZitadelServerRefusedException|ZitadelServerUnavailableException
     */
    public function sessions(array $query = []): array
    {
        return $this->read('users/me/sessions', true, $query);
    }

    /**
     * The own passkeys.
     *
     * @param array<string, string> $query
     * @return array<array-key, mixed>
     * @throws ZitadelServerRefusedException|ZitadelServerUnavailableException
     */
    public function passkeys(array $query = []): array
    {
        return $this->read('users/me/passkeys', true, $query);
    }

    /**
     * The linked accounts of identity providers.
     *
     * @param array<string, string> $query
     * @return array<array-key, mixed>
     * @throws ZitadelServerRefusedException|ZitadelServerUnavailableException
     */
    public function identityLinks(array $query = []): array
    {
        return $this->read('users/me/identity_links', true, $query);
    }

    /**
     * The granted consents.
     *
     * @param array<string, string> $query
     * @return array<array-key, mixed>
     * @throws ZitadelServerRefusedException|ZitadelServerUnavailableException
     */
    public function consents(array $query = []): array
    {
        return $this->read('users/me/consents', true, $query);
    }

    /**
     * Says whether the user has a password.
     *
     * @param array<string, string> $query
     * @return array<array-key, mixed>
     * @throws ZitadelServerRefusedException|ZitadelServerUnavailableException
     */
    public function passwordState(array $query = []): array
    {
        return $this->read('users/me/password', true, $query);
    }

    /**
     * The own personal access tokens of the platform, without their secrets.
     *
     * @param array<string, string> $query
     * @return array<array-key, mixed>
     * @throws ZitadelServerRefusedException|ZitadelServerUnavailableException
     */
    public function accessTokens(array $query = []): array
    {
        return $this->read('users/me/personal_access_tokens', false, $query);
    }

    /**
     * The teams of the user.
     *
     * @param array<string, string> $query
     * @return array<array-key, mixed>
     * @throws ZitadelServerRefusedException|ZitadelServerUnavailableException
     */
    public function teams(array $query = []): array
    {
        return $this->read('users/me/teams', true, $query);
    }

    /**
     * @param array<string, string> $query
     * @return array<array-key, mixed>
     */
    private function read(string $path, bool $inProject, array $query): array
    {
        $base = 'platform';
        if ($inProject) {
            $project = $query['project_id'] ?? '';
            $project = $project === '' ? $this->projectId->value : $project;
            unset($query['project_id']);
            $base = 'projects/' . rawurlencode($project);
        }
        $address = rtrim($this->server->value, '/') . '/api/v1/' . $base . '/' . $path
            . ($query === [] ? '' : '?' . http_build_query($query, '', '&', PHP_QUERY_RFC3986));
        $request = $this->http->requestFactory->createRequest('GET', $address)
            ->withHeader('Accept', 'application/json')
            ->withHeader('Cookie', '__Host-zitadel_session=' . $this->token->reveal());
        $host = $this->http->uriFactory->createUri($this->server->value)->getHost();
        [$status, $body] = new Transport($this->http, [$host])->send($request);
        $document = $status >= 200 && $status < 300 ? Json::object($body) : null;

        return $document ?? throw new ZitadelServerRefusedException('The server refused the read.');
    }
}
