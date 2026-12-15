<?php

namespace App\Controller;

use App\Entity\Course;
use App\Entity\ContentItem;
use App\Entity\User;
use App\Repository\CourseRepository;
use App\Repository\CourseUserRepository;
use App\Repository\UserRepository;
use App\Response\ApiResponse;
use App\Services\LmsApiService;
use App\Services\LmsFetchService;
use App\Services\EqualAccessService;
use App\Services\ScannerService;
use App\Services\ScanProgressService;
use App\Services\SessionService;
use App\Services\UtilityService;
use Doctrine\ORM\EntityManagerInterface;
use Doctrine\Persistence\ManagerRegistry;
use Symfony\Component\HttpFoundation\JsonResponse;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\Routing\Attribute\Route;
use Symfony\Component\DependencyInjection\Attribute\Autowire;
use Symfony\Component\EventDispatcher\EventDispatcherInterface;
use Symfony\Component\HttpKernel\KernelEvents;

class SyncController extends ApiController
{
    protected $maxAge = '1D';

    /** @var UtilityService $util */
    protected $util;

    private ManagerRegistry $doctrine;

    public function __construct(
        ManagerRegistry $doctrine,
        #[Autowire('%app.version%')] private readonly string $version
    )
    {
        $this->doctrine = $doctrine;
    }

    private function isCurrentVersion(Course $course): bool
    {
        return (bool) $course->getLatestReport();
    }

    private function executeScan(Course $course, LmsFetchService $lmsFetch, ScanProgressService $progress, bool $force)
    {

        $response = new ApiResponse();
        $user = $this->getUser();
        $reportArr = false;

        try {
            $lmsFetch->refreshLmsContent($course, $user, $force, function ($phase, $completed, $total) use ($progress, $course) {
                $progress->update($course->getId(), $phase, $completed, $total);
            });

            $report = $course->getLatestReport();

            if (!$report) {
                throw new \Exception('msg.no_report_created');
            }

            $reportArr = $report->toArray();
            $reportArr['files'] = $course->getFileItems();
            $reportArr['issues'] = $course->getAllIssues();
            $reportArr['contentItems'] = $course->getContentItems();
            $reportArr['contentSections'] = $lmsFetch->getCourseSections($course, $user);

            $response->setData($reportArr);

            $progress->finish($course->getId(), 'complete', 1);
        } catch (\Throwable $e) {
            $progress->finish($course->getId(), 'failed');
            if ('msg.course_scanning' === $e->getMessage()) {
                $response->addMessage($e->getMessage(), 'error', 0);
            } else {
                $response->addMessage($e->getMessage(), 'error', 0);
            }
        }

        return new JsonResponse($response);
    }

    private function startScan(Course $course, SessionService $sessionService, LmsFetchService $lmsFetch, ScanProgressService $progress, Request $request, EventDispatcherInterface $events, bool $force): JsonResponse
    {
        $response = new ApiResponse();
        $started = false;

        try {
            if (!$this->userHasCourseAccess($course, $sessionService)) {
                throw new \Exception('msg.no_permissions');
            }
            if ($course->isDirty()) {
                throw new \Exception('msg.course_scanning');
            }
            if (!$course->isActive()) {
                $response->setData(0);
                throw new \Exception('msg.sync.course_inactive');
            }
            if (!$progress->start($course->getId())) {
                $response->setData(['scanInProgress' => true]);
                return new JsonResponse($response);
            }
            $started = true;

            // Release the session lock so polling requests can proceed.
            if ($request->hasSession() && $request->getSession()->isStarted()) {
                $request->getSession()->save();
            }
            ignore_user_abort(true);

            // This listener triggers the executeScan function when KernelEvents::TERMINATE occurs.
            // That means that as soon as this thread is done and the response is returned.
            // https://symfony.com/doc/current/event_dispatcher.html#creating-an-event-listener
            // https://symfony.com/doc/current/components/http_kernel.html#8-the-kernel-terminate-event
            $events->addListener(KernelEvents::TERMINATE, function () use ($course, $lmsFetch, $progress, $force) {
                $this->executeScan($course, $lmsFetch, $progress, $force);
            });
            $response->setData(['scanInProgress' => true]);
        } catch (\Throwable $e) {
            if ($started) {
                $progress->finish($course->getId(), 'failed');
            }
            $response->addMessage($e->getMessage(), 'error', 0);
        }

        return new JsonResponse($response);
    }

    #[Route('/api/sync/{course}', name: 'request_sync')]
    public function requestSync(SessionService $sessionService, LmsFetchService $lmsFetch, ScanProgressService $progress, Course $course, Request $request, EventDispatcherInterface $events)
    {
        // A failed scan may have changed LMS metadata before it stopped.
        // Revisit all content on retry rather than trusting incremental dates.
        $force = ! $this->isCurrentVersion($course) || in_array($progress->get($course->getId())['status'], ['failed', 'running'], true);

        return $this->startScan($course, $sessionService, $lmsFetch, $progress, $request, $events, $force);
    }

    #[Route('/api/sync/rescan/{course}', name: 'full_rescan')]
    public function fullCourseRescan(SessionService $sessionService, LmsFetchService $lmsFetch, ScanProgressService $progress, Course $course, Request $request, EventDispatcherInterface $events)
    {
        return $this->startScan($course, $sessionService, $lmsFetch, $progress, $request, $events, true);
    }

    #[Route('/api/sync/status/{course}', name: 'scan_status', methods: ['GET'])]
    public function scanStatus(SessionService $sessionService, LmsFetchService $lmsFetch, ScanProgressService $progress, Course $course): JsonResponse
    {
        if (!$this->userHasCourseAccess($course, $sessionService)) {
            return new JsonResponse(['error' => 'msg.no_permissions'], 403);
        }

        $active = $progress->isActive($course->getId());
        $status = $progress->get($course->getId());
        $status['active'] = $active;
        if ($status["status"] == "complete" && !$status["active"]) {
            $user = $this->getUser();
            $report = $course->getLatestReport();
            $reportArr = $report->toArray();
            $reportArr['files'] = $course->getFileItems();
            $reportArr['issues'] = $course->getAllIssues();
            $reportArr['contentItems'] = $course->getContentItems();
            $reportArr['contentSections'] = $lmsFetch->getCourseSections($course, $user);
            $status['data'] = $reportArr;
            $status['messages'][] = [
                'message' => 'msg.sync.completed',
                'severity' => 'success',
                'timeout' => 5000,
                'visible' => true,
            ];
        }
        $response = new JsonResponse($status);
        $response->headers->set('Cache-Control', 'no-store, private');
        return $response;
    }

    #[Route('/api/sync/content/{contentItem}', name: 'content_sync', methods: ['GET'])]
    public function requestContentSync(SessionService $sessionService, ContentItem $contentItem, LmsFetchService $lmsFetch, ScannerService $scanner, Request $request)
    {
        $response = new ApiResponse();
        $course = $contentItem->getCourse();
        $user = $this->getUser();

        try {
            // Check if user has access to course
            if (!$this->userHasCourseAccess($course, $sessionService)) {
                throw new \Exception('msg.no_permissions');
            }

            $useReport = $request->query->getBoolean('report');

            // Delete old issues
            $lmsFetch->deleteContentItemIssues([$contentItem]);

            // Rescan the contentItem
            $report = $scanner->scanContentItem($contentItem, null, $this->util);

            // Add rescanned Issues to database
            foreach ($report->issues as $issue) {
                if(isset($issue->isGeneric)) {
                  $lmsFetch->createGenericIssue($issue, $contentItem);
                }
            }

            $response->addMessage('Successfully scanned content', 'success', 5000);
            // Update report
            if ($useReport) {
                $reportArr = $this->updateReport($course, $user, $lmsFetch);
                $response->setData($reportArr);
            }
        } catch (\Exception $e) {
            $response->addMessage($e->getMessage(), 'error');
        }

        return new JsonResponse($response);
    }

    #[Route('/api/courses/{course}/reports/update', name: 'update_and_get_reports', methods: ['GET'])]
    public function updateAndGetReport(SessionService $sessionService, LmsFetchService $lmsFetch, Course $course)
    {
        $response = new ApiResponse();
        $user = $this->getUser();
        try {
            if (!$this->userHasCourseAccess($course, $sessionService)) {
                throw new \Exception("msg.no_permissions");
            }
            $reportArr = $this->updateReport($course, $user, $lmsFetch);
            if (!$reportArr) {
                throw new \Exception("Unable to update report.");
            }
            $response->addMessage('Successfully updated and fetched report', 'success', 5000);
            $response->setData($reportArr);
        } catch (\Exception $e) {
            $response->addError($e->getMessage());
        }
        return new JsonResponse($response);
    }

    private function updateReport($course, $user, LmsFetchService $lmsFetch)
    {
        $report = $lmsFetch->updateReport($course, $user);
        if (!$report) {
            throw new \Exception('msg.no_report_created');
        }

        $reportArr = $report->toArray();
        $reportArr['files'] = $course->getFileItems();
        $reportArr['issues'] = $course->getAllIssues();
        $reportArr['contentItems'] = $course->getContentItems();
        $reportArr['contentSections'] = $lmsFetch->getCourseSections($course, $user);

        return $reportArr;
    }
}
