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
use Zitadel\Auth\Failure\ZitadelProofInvalidException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Failure\ZitadelTokenInvalidException;
use Zitadel\Auth\Identifier\ZitadelScope;
use Zitadel\Auth\Internal\Dpop;
use Zitadel\Auth\Internal\Form;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\Nonces;
use Zitadel\Auth\Internal\Telemetry;
use Zitadel\Auth\Internal\Transport;
use Zitadel\Auth\Metadata\ZitadelDiscovery;
use Zitadel\Auth\Metadata\ZitadelServerMetadata;
use Zitadel\Auth\Port\ZitadelServices;
use Zitadel\Auth\Proof\ZitadelDPoPSender;
use Zitadel\Auth\Telemetry\ZitadelAttributes;

/**
 * Sends the calls that carry the credential of the application.
 */
final readonly class ZitadelTokenClient
{
    private Nonces $nonces;

    /**
     * @param list<string>|null $trustedHosts hosts that can be private; the issuer host by default
     * @param ZitadelDPoPSender|null $dpop binds the tokens of the grants to its key
     *                                    (RFC 9449), and proves introspection and revocation
     */
    public function __construct(
        private ZitadelServices $services,
        private ZitadelDiscovery $discovery,
        private ZitadelCredentialInterface $credential,
        private ?array $trustedHosts = null,
        private ?ZitadelDPoPSender $dpop = null,
    ) {
        $this->nonces = new Nonces();
    }

    /** A client that proves itself in another way, and keeps the binding of its tokens. */
    public function withCredential(ZitadelCredentialInterface $credential): self
    {
        // The server and its nonces stay the same.
        return clone($this, ['credential' => $credential]);
    }

    public function metadata(): ZitadelServerMetadata
    {
        return $this->discovery->metadata();
    }

    /**
     * Asks the server about a token (RFC 7662).
     *
     * @return array<string, mixed> the JSON answer
     * @throws ZitadelServerRefusedException when the server refuses
     * @throws ZitadelCredentialFailedException when the credential cannot be made
     */
    public function introspect(#[\SensitiveParameter] string $token): array
    {
        return $this->post('introspection_endpoint', ['token' => $token]);
    }

    /**
     * Revokes a token at the server (RFC 7009).
     *
     * @throws ZitadelServerRefusedException when the server refuses
     * @throws ZitadelCredentialFailedException when the credential cannot be made
     */
    public function revoke(#[\SensitiveParameter] string $token, ?string $hint = null): void
    {
        $this->post('revocation_endpoint', ['token' => $token] + ($hint === null ? [] : ['token_type_hint' => $hint]));
    }

    /**
     * @param \Closure(): array<string, mixed> $request
     * @return array<string, mixed>
     */
    private function measured(string $grant, \Closure $request): array
    {
        $measured = [ZitadelAttributes::GRANT_TYPE => $grant];

        return Telemetry::span(ZitadelAttributes::SPAN_TOKEN_REQUEST, $measured, function (\Closure $set) use ($request, $measured): array {
            try {
                $answer = $request();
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
     * Sends a grant to the token endpoint.
     *
     * @return array<string, mixed>
     */
    private function grant(ZitadelGrantInterface $grant): array
    {
        $parameters = $grant->parameters();
        $type = $parameters['grant_type'] ?? '';

        return $this->measured(is_string($type) ? $type : '', function () use ($grant, $parameters): array {
            // A server without DPoP would give a bearer token.
            if (
                $this->dpop !== null
                && !in_array($this->dpop->algorithm, $this->metadata()->strings('dpop_signing_alg_values_supported'), true)
            ) {
                throw new ZitadelServerRefusedException('The server does not accept these DPoP proofs.', standard: Dpop::STANDARD);
            }

            return $this->post('token_endpoint', $parameters, $grant->parameters(...));
        });
    }

    /**
     * With DPoP, a server that asks for its nonce gets the request once more.
     *
     * @param non-empty-string $endpoint
     * @param array<string, string|list<string>> $form
     * @param (\Closure(): array<string, string|list<string>>)|null $again the parameters of the
     *                                        second attempt; the first ones when null
     * @return array<string, mixed>
     */
    private function post(string $endpoint, #[\SensitiveParameter] array $form, ?\Closure $again = null): array
    {
        $key = $this->metadata()->endpoint($endpoint)->toString();
        $before = $this->nonces->get($key);
        try {
            return $this->request($endpoint, $form);
        } catch (ZitadelServerRefusedException $e) {
            if ($e->serverError !== 'use_dpop_nonce' || $this->nonces->get($key) === $before) {
                throw $e;
            }

            return $this->request($endpoint, $again === null ? $form : $again());
        }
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
        $key = $address->toString();
        $request = $this->dpop?->prove($request, null, $this->nonces->get($key)) ?? $request;
        $trusted = $http->uriFactory->createUri($metadata->issuer->value)->getHost();
        [$status, $body, $response] = new Transport($http, $this->trustedHosts ?? [$trusted])->send($request);
        if ($this->dpop !== null) {
            $this->nonces->keep($key, $response);
        }
        $answer = Json::object($body);
        if ($status === 200) {
            return $answer ?? [];
        }
        $error = is_string($answer['error'] ?? null) ? $answer['error'] : null;
        $description = is_string($answer['error_description'] ?? null) ? $answer['error_description'] : null;
        $consent = $error === 'consent_required';
        throw new ZitadelServerRefusedException(
            'The server refused the request.',
            serverError: $error,
            serverDescription: $description,
            consentUrl: $consent && is_string($answer['consent_url'] ?? null) ? $answer['consent_url'] : null,
            consentCause: $consent && is_string($answer['cause'] ?? null) ? $answer['cause'] : null,
        );
    }

    /** Reads `expires_in` as the Node library does: a number or a text, and nothing as zero. */
    private static function seconds(mixed $value): ?int
    {
        if ($value === null || is_bool($value) || (is_string($value) && trim($value) === '')) {
            $value = (int) $value;
        }
        if (!is_int($value) && !is_float($value) && !(is_string($value) && is_numeric($value))) {
            return null;
        }
        $seconds = (float) $value;

        return is_finite($seconds) ? (int) floor(max(-1.0e12, min($seconds, 1.0e12))) : null;
    }

    /**
     * Asks the token endpoint for tokens.
     */
    public function send(ZitadelGrantInterface $grant): ZitadelTokenSet
    {
        $started = $this->services->clock->now()->getTimestamp();
        $answer = $this->grant($grant);
        $type = $answer['token_type'] ?? null;
        $access = $answer['access_token'] ?? null;
        $wanted = $this->dpop === null ? 'Bearer' : 'DPoP';
        if (!is_string($access) || $access === '' || !is_string($type) || strcasecmp($type, $wanted) !== 0) {
            // A bearer token is never used in the place of a bound one.
            throw $this->dpop === null
                ? new ZitadelTokenInvalidException('The server answered with no usable token.')
                : new ZitadelProofInvalidException('The server answered with no bound token.', standard: Dpop::STANDARD);
        }
        $refresh = $answer['refresh_token'] ?? null;
        $id = $answer['id_token'] ?? null;
        $expires = array_key_exists('expires_in', $answer) ? self::seconds($answer['expires_in']) : null;
        $scopes = [];
        foreach (explode(' ', is_string($answer['scope'] ?? null) ? $answer['scope'] : '') as $scope) {
            if ($scope !== '') {
                $scopes[] = new ZitadelScope($scope);
            }
        }

        return new ZitadelTokenSet(
            new ZitadelAccessToken($access),
            $expires === null ? null : $started + $expires,
            is_string($refresh) && $refresh !== '' ? new ZitadelRefreshToken($refresh) : null,
            is_string($id) && $id !== '' ? new ZitadelIdToken($id) : null,
            $scopes,
        );
    }
}
