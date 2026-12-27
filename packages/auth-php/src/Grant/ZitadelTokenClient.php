<?php

declare(strict_types=1);

namespace Zitadel\Auth\Grant;

use Zitadel\Auth\Credential\ZitadelAccessToken;
use Zitadel\Auth\Credential\ZitadelCredentialInterface;
use Zitadel\Auth\Credential\ZitadelIdToken;
use Zitadel\Auth\Credential\ZitadelRefreshToken;
use Zitadel\Auth\Credential\ZitadelTokenRequest;
use Zitadel\Auth\Failure\ZitadelAuthException;
use Zitadel\Auth\Failure\ZitadelCredentialFailedException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Internal\Form;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Internal\Transport;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;
use Zitadel\Auth\Port\ZitadelServices;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * Sends the calls that carry the credential of the application.
 */
final readonly class ZitadelTokenClient
{
    /**
     * @param list<string>|null $trustedHosts hosts that can be private; the issuer host by default
     */
    public function __construct(
        private ZitadelServices $services,
        private ZitadelDiscovery $discovery,
        private ZitadelCredentialInterface $credential,
        private ?array $trustedHosts = null,
    ) {}

    public function metadata(): ZitadelServerMetadata
    {
        return $this->discovery->metadata();
    }

    /**
     * Posts a form to an endpoint of the server.
     *
     * @param non-empty-string $endpoint the metadata name, such as `token_endpoint`
     * @param array<string, string|list<string>> $form
     * @return array<string, mixed> the JSON answer; empty when the answer has no body
     * @throws ZitadelServerRefusedException when the server refuses
     * @throws ZitadelCredentialFailedException when the credential cannot be made
     */
    public function post(string $endpoint, #[\SensitiveParameter] array $form): array
    {
        if ($endpoint !== 'token_endpoint') {
            return $this->request($endpoint, $form);
        }
        $grant = $form['grant_type'] ?? '';
        $grant = is_string($grant) ? $grant : '';
        $measured = [ZitadelAttributes::GRANT_TYPE => $grant];

        return Telemetry::span(ZitadelAttributes::SPAN_TOKEN_REQUEST, $measured, function (\Closure $set) use ($endpoint, $form, $measured): array {
            try {
                $answer = $this->request($endpoint, $form);
            } catch (ZitadelAuthException $e) {
                if ($e->serverError !== null) {
                    $set(ZitadelAttributes::SERVER_ERROR, $e->serverError);
                }
                Telemetry::count(
                    ZitadelAttributes::METRIC_TOKEN_REQUESTS,
                    [...$measured, ZitadelAttributes::ERROR_CODE => $e->errorCode->value],
                );
                throw $e;
            }
            Telemetry::count(ZitadelAttributes::METRIC_TOKEN_REQUESTS, $measured);

            return $answer;
        });
    }

    /**
     * @param non-empty-string $endpoint
     * @param array<string, string|list<string>> $form
     * @return array<string, mixed>
     */
    private function request(string $endpoint, #[\SensitiveParameter] array $form): array
    {
        $metadata = $this->metadata();
        $address = $metadata->endpoint($endpoint);
        $authenticated = $this->credential->authenticate(new ZitadelTokenRequest($address, $form));
        $http = $this->services->http;
        $request = $http->requestFactory->createRequest('POST', $address->toString())
            ->withHeader('Content-Type', 'application/x-www-form-urlencoded')
            ->withHeader('Accept', 'application/json')
            ->withBody($http->streamFactory->createStream(
                Form::encode($authenticated->parameters, PHP_QUERY_RFC1738),
            ));
        foreach ($authenticated->headers as $name => $value) {
            $request = $request->withHeader($name, $value);
        }
        $trusted = $http->uriFactory->createUri($metadata->issuer->value)->getHost();
        [$status, $body] = new Transport($http, $this->trustedHosts ?? [$trusted])->send($request);
        $answer = Json::object($body);
        if ($status === 200) {
            return $answer ?? [];
        }
        $error = is_string($answer['error'] ?? null) ? $answer['error'] : null;
        $description = is_string($answer['error_description'] ?? null) ? $answer['error_description'] : null;
        throw new ZitadelServerRefusedException(
            'The server refused the request.',
            serverError: $error,
            serverDescription: $description,
        );
    }

    /**
     * Asks the token endpoint for tokens.
     */
    public function send(ZitadelGrantInterface $grant): ZitadelTokenSet
    {
        $answer = $this->post('token_endpoint', $grant->parameters());
        $type = $answer['token_type'] ?? null;
        $access = $answer['access_token'] ?? null;
        if (!is_string($access) || $access === '' || !is_string($type) || strcasecmp($type, 'Bearer') !== 0) {
            throw new ZitadelTokenInvalidException('The server answered with no usable token.');
        }
        $refresh = $answer['refresh_token'] ?? null;
        $id = $answer['id_token'] ?? null;
        $expires = $answer['expires_in'] ?? null;
        $scopes = [];
        foreach (explode(' ', is_string($answer['scope'] ?? null) ? $answer['scope'] : '') as $scope) {
            if ($scope !== '') {
                $scopes[] = new ZitadelScope($scope);
            }
        }

        return new ZitadelTokenSet(
            new ZitadelAccessToken($access),
            is_int($expires) && $expires > 0 ? $this->services->clock->now()->getTimestamp() + $expires : null,
            is_string($refresh) && $refresh !== '' ? new ZitadelRefreshToken($refresh) : null,
            is_string($id) && $id !== '' ? new ZitadelIdToken($id) : null,
            $scopes,
        );
    }
}
