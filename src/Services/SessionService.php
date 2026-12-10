<?php

namespace App\Services;

use App\Entity\UserSession;
use App\Repository\UserSessionRepository;
use Doctrine\DBAL\LockMode;
use Doctrine\Persistence\ManagerRegistry;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\RequestStack;
use Symfony\Component\Uid\Uuid;

const FIVE_MINUTES = 300;

class SessionService
{
    protected UserSessionRepository $sessionRepo;
    protected Request $request;
    protected ?UserSession $userSession = null;
    protected ManagerRegistry $doctrine;

    public function __construct(
        UserSessionRepository $sessionRepo,
        RequestStack $requestStack,
        ManagerRegistry $doctrine,
    ) {
        $this->sessionRepo = $sessionRepo;
        $this->request = $requestStack->getCurrentRequest();
        $this->doctrine = $doctrine;
    }

    public function getSession(?string $uuid = null): UserSession
    {
        if (empty($uuid) && !empty($this->userSession)) {
            return $this->userSession;
        }

        // Check request header
        if (!$uuid) {
            $uuid = $this->request->headers->get('X-AUTH-TOKEN');
        }

        // Check request GET params
        if (!$uuid) {
            $uuid = $this->request->query->get('auth_token');
        }

        // Check PHP session for a UUID
        if (!$uuid) {
            $uuid = $this->request->cookies->get('AUTH_TOKEN');
        }

        // Check state for UUID from Oauth
        if (!$uuid) {
            $uuid = $this->request->query->get('state');
        }

        $userSession = null;

        if ($uuid) {
            $userSession = $this->sessionRepo->findOneBy(['uuid' => $uuid]);
        }

        if ($userSession === null) {
            $this->userSession = $this->createSession();
        } else {
            $this->userSession = $userSession;
        }

        return $this->userSession;
    }

    public function hasSession(?string $uuid = null): bool
    {
        if (empty($uuid) && !empty($this->userSession)) {
            return true;
        }

        // Check request header
        if (!$uuid) {
            $uuid = $this->request->headers->get('X-AUTH-TOKEN');
        }

        // Check request GET params
        if (!$uuid) {
            $uuid = $this->request->query->get('auth_token');
        }

        // Check PHP session for a UUID
        if (!$uuid) {
            $uuid = $this->request->cookies->get('AUTH_TOKEN');
        }

        if ($uuid) {
            $userSession = $this->sessionRepo->findOneBy(['uuid' => $uuid]);

            if ($userSession) {
                $this->userSession = $userSession;
            }
        }

        return !empty($this->userSession);
    }

    public function removeExpiredSessions(): void
    {
        $userId = $this->userSession->get('userId');

        $userSessions = $this->sessionRepo->findByUser($userId);

        foreach ($userSessions as $userSess) {
            if ($userSess != $this->userSession) {
                $this->doctrine->getManager()->remove($userSess);
            }
        }

        $this->doctrine->getManager()->flush();
    }

    protected function createSession(): UserSession
    {
        $session = new UserSession();

        $session->setCreated(new \DateTime('now'));
        $uuid = Uuid::v4();
        $session->setUuid($uuid->toRfc4122());

        $this->doctrine->getManager()->persist($session);

        return $session;
    }

    public function generateNonce(): string
    {
        $session = $this->getSession();
        $nonce = bin2hex(random_bytes(8));
        $session->set('nonce', [$nonce, time()]);
        $this->doctrine->getManager()->flush();
        return $nonce;
    }

    public function verifyNonce(UserSession $session, string $nonceToVerify): bool
    {
        $entityManager = $this->doctrine->getManager();
        $connection = $entityManager->getConnection();
        $connection->beginTransaction();

        try {
            // Refresh under a write lock so concurrent callbacks cannot both
            // validate the same in-memory nonce value.
            $entityManager->refresh($session, LockMode::PESSIMISTIC_WRITE);

            $sessionData = $session->getData() ?? [];
            $nonceData = $sessionData['nonce'] ?? null;

            // Consume the nonce whether it is valid or not, and persist the
            // removal before returning a validation result.
            if (array_key_exists('nonce', $sessionData)) {
                $session->removeData('nonce');
                $entityManager->flush();
            }

            $connection->commit();
        } catch (\Throwable $exception) {
            $connection->rollBack();
            throw $exception;
        }

        if (
            !is_array($nonceData)
            || !isset($nonceData[0], $nonceData[1])
            || !is_string($nonceData[0])
            || !is_int($nonceData[1])
        ) {
            return false;
        }

        $now = time();

        return $nonceData[1] <= $now
            && $now - $nonceData[1] < FIVE_MINUTES
            && hash_equals($nonceData[0], $nonceToVerify);
    }
}
