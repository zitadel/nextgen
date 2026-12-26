<?php

declare(strict_types=1);

namespace Zitadel\Auth\AuthZen;

use Zitadel\Auth\Failure\ZitadelConfigInvalidException;
use Zitadel\Auth\Failure\ZitadelServerRefusedException;
use Zitadel\Auth\Internal\Address;
use Zitadel\Auth\Internal\Json;
use Zitadel\Auth\Internal\Transport;
use Zitadel\Auth\Mcp\ZitadelCoazEvaluatorInterface;
use Zitadel\Auth\Permission\ZitadelAction;
use Zitadel\Auth\Permission\ZitadelAnswer;
use Zitadel\Auth\Permission\ZitadelDeciderInterface;
use Zitadel\Auth\Permission\ZitadelQuestion;
use Zitadel\Auth\Token\ZitadelTokenSourceInterface;
use Zitadel\Auth\ZitadelAuth;

/**
 * Asks a policy decision point with the OpenID AuthZEN Authorization API 1.0. It never caches an
 * answer, and every failure means that nothing is allowed.
 */
final class ZitadelAuthZenDecider implements ZitadelDeciderInterface, ZitadelCoazEvaluatorInterface
{
    private const string ONE = '/access/v1/evaluation';
    private const string ALL = '/access/v1/evaluations';

    /** @var array{string, string|null}|null */
    private ?array $addresses = null;

    private readonly Transport $transport;

    private readonly ZitadelTokenSourceInterface $tokens;

    /**
     * @param string|null $endpoint the base address; the default is found through the issuer
     * @param ZitadelTokenSourceInterface|null $tokenSource the service token by default
     */
    public function __construct(
        private readonly ZitadelAuth $auth,
        private readonly ?string $endpoint = null,
        ?ZitadelTokenSourceInterface $tokenSource = null,
        private readonly int $maxEvaluations = 20,
        private readonly ZitadelIdEncoding $idEncoding = ZitadelIdEncoding::None,
    ) {
        if ($maxEvaluations < 1) {
            throw new ZitadelConfigInvalidException('maxEvaluations', 'must be positive');
        }
        $hosts = [(string) new \Uri\Rfc3986\Uri($auth->discovery->metadata()->issuer->value)->getHost()];
        if ($endpoint !== null) {
            $hosts[] = $this->secureHost($endpoint);
        }
        $this->transport = new Transport($auth->services->http, $hosts);
        $this->tokens = $tokenSource ?? $auth->serviceTokens();
    }

    #[\Override]
    public function decide(array $questions): array
    {
        return $this->evaluate(array_map(static function (ZitadelQuestion $q): ZitadelEvaluation {
            if (!$q->subject instanceof ZitadelAction || $q->object === null) {
                throw new ZitadelConfigInvalidException('decider', 'answers only actions on objects');
            }

            return new ZitadelEvaluation(
                new ZitadelEntity('identity', $q->principal->id->value),
                $q->subject->name,
                new ZitadelEntity($q->object->type, $q->object->id),
                [...$q->context, ...($q->team === null ? [] : ['team' => $q->team->value])],
            );
        }, $questions));
    }

    /**
     * @param list<ZitadelEvaluation> $evaluations
     * @return list<ZitadelAnswer> one for each question, in the same order
     */
    public function evaluate(array $evaluations): array
    {
        if ($evaluations === []) {
            return [];
        }
        if (count($evaluations) > $this->maxEvaluations) {
            throw new ZitadelConfigInvalidException('maxEvaluations', 'is exceeded');
        }
        [$one, $all] = $this->addresses();
        $wire = array_map($this->wire(...), $evaluations);
        if (count($wire) > 1 && $all !== null) {
            [$status, $answer] = $this->post($all, [
                'evaluations' => $wire,
                'options' => ['evaluations_semantic' => 'execute_all'],
            ]);
            if ($status === 200) {
                $list = $answer['evaluations'] ?? null;
                if (!is_array($list) || count($list) !== count($wire)) {
                    throw new ZitadelServerRefusedException('The decision point sent the wrong number of answers.');
                }

                return array_map($this->answer(...), array_values($list));
            }
            if ($status !== 404) {
                throw new ZitadelServerRefusedException('The decision point refused the questions.');
            }
        }

        return array_map(function (array $question) use ($one): ZitadelAnswer {
            [$status, $answer] = $this->post($one, $question);
            if ($status !== 200) {
                throw new ZitadelServerRefusedException('The decision point refused the question.');
            }

            return $this->answer($answer);
        }, $wire);
    }

    private function answer(mixed $value): ZitadelAnswer
    {
        $decision = is_array($value) ? ($value['decision'] ?? null) : null;
        if (!is_bool($decision)) {
            throw new ZitadelServerRefusedException('The decision point sent no decision.');
        }

        return new ZitadelAnswer($decision);
    }

    /** @return array<string, mixed> */
    private function wire(ZitadelEvaluation $evaluation): array
    {
        $entity = fn(ZitadelEntity $e): array => ['type' => $this->encode($e->type), 'id' => $this->encode($e->id)];
        $wire = [
            'subject' => $entity($evaluation->subject),
            'action' => ['name' => $evaluation->action],
            'resource' => $entity($evaluation->resource),
        ];

        return $evaluation->context === [] ? $wire : [...$wire, 'context' => $evaluation->context];
    }

    private function encode(string $value): string
    {
        if ($this->idEncoding !== ZitadelIdEncoding::OpenFga) {
            return $value;
        }

        return (string) preg_replace_callback('/[:#@%\s]/', static fn(array $m): string => sprintf('%%%02X', ord($m[0])), $value);
    }

    /** @return array{string, string|null} */
    private function addresses(): array
    {
        if ($this->addresses !== null) {
            return $this->addresses;
        }
        if ($this->endpoint !== null) {
            $base = rtrim($this->endpoint, '/');

            return $this->addresses = [$base . self::ONE, $base . self::ALL];
        }
        $issuer = rtrim($this->auth->discovery->metadata()->issuer->value, '/');
        $request = $this->auth->services->http->requestFactory->createRequest('GET', $this->configurationUrl($issuer));
        [$status, $body] = $this->transport->send($request);
        $document = $status === 200 ? Json::object($body) : null;
        $one = $document['access_evaluation_endpoint'] ?? null;
        $all = $document['access_evaluations_endpoint'] ?? null;
        if (!is_string($one)) {
            throw new ZitadelServerRefusedException('The server has no decision point.');
        }
        $named = $document['policy_decision_point'] ?? null;
        if (!is_string($named) || rtrim($named, '/') !== $issuer) {
            throw new ZitadelConfigInvalidException('policy_decision_point', 'must be the issuer');
        }
        $this->secureHost($one);
        if (is_string($all)) {
            $this->secureHost($all);
        }

        return $this->addresses = [$one, is_string($all) ? $all : null];
    }

    /**
     * @param array<string, mixed> $body
     * @return array{int, array<string, mixed>}
     */
    private function post(string $address, array $body): array
    {
        $http = $this->auth->services->http;
        $request = $http->requestFactory->createRequest('POST', $address)
            ->withHeader('Content-Type', 'application/json')
            ->withHeader('Accept', 'application/json')
            ->withHeader('Authorization', 'Bearer ' . $this->tokens->token()->reveal())
            ->withBody($http->streamFactory->createStream(Json::encode($body)));
        [$status, $answer] = $this->transport->send($request);

        return [$status, Json::object($answer) ?? []];
    }

    /**
     * Puts the well-known part between the host and the path of the identifier of the decision point
     * (AuthZEN 1.0, section 9.2).
     */
    private function configurationUrl(string $identifier): string
    {
        $uri = new \Uri\Rfc3986\Uri($identifier);

        return $uri->withPath('/.well-known/authzen-configuration' . rtrim($uri->getRawPath(), '/'))->toRawString();
    }

    private function secureHost(string $endpoint): string
    {
        $uri = \Uri\Rfc3986\Uri::parse($endpoint);
        $host = $uri === null ? '' : (string) $uri->getHost();
        $scheme = $uri?->getScheme();
        if ($host === '' || ($scheme !== 'https' && !($scheme === 'http' && Address::isLoopback($host)))) {
            throw new ZitadelConfigInvalidException('endpoint', 'must use https');
        }

        return $host;
    }
}
