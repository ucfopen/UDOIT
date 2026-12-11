<?php

namespace App\Services;

use App\Entity\ContentItem;
use App\Entity\Course;
use App\Entity\FileItem;
use App\Entity\Issue;
use App\Entity\Report;
use App\Entity\User;
use App\Services\EqualAccessService;
use App\Services\LmsApiService;
use App\Services\ScannerService;
use Doctrine\Persistence\ManagerRegistry;
use Symfony\Component\DependencyInjection\Attribute\Autowire;
use Symfony\Component\Console\Output\ConsoleOutput;

class LmsFetchService {

    /** @var App\Services\LmsApiService $lmsApi */
    protected $lmsApi;

    protected $lmsUser;

    /** @var ScannerService $scannerService */
    private $scanner;

    /** @var EqualAccessService $equalAccessService */
    private $equalAccess;

    /** @var ManagerRegistry $doctrine */
    protected $doctrine;

    /** @var UtilityService $util */
    protected $util;

    const ISSUE_TYPE_SUGGESTION = 'suggestion';
    const ISSUE_TYPE_ERROR = 'error';

    public function __construct(
        LmsApiService $lmsApi,
        LmsUserService $lmsUser,
        EqualAccessService $equalAccess,
        ScannerService $scanner,
        ManagerRegistry $doctrine,
        UtilityService $util,
        #[Autowire('%app.version%')] private readonly string $version
    )
    {
        $this->lmsApi = $lmsApi;
        $this->lmsUser = $lmsUser;
        $this->scanner = $scanner;
        $this->equalAccess = $equalAccess;
        $this->scanner = $scanner;
        $this->doctrine = $doctrine;
        $this->util = $util;
    }

    /**
     * Course Refresh has these steps:
     * 1) Update course structure
     * 2) Find any updated content
     * 3) Create new report
     * 4) Link unchanged issues to new report
     * 5) Process updated content
     */
    public function refreshLmsContent(Course $course, User $user, $force = false, ?callable $progress = null)
    {
        try {
            $output = new ConsoleOutput();
            $lms = $this->lmsApi->getLms($user);

            $apiStatus = $this->lmsUser->validateApiKey($user);
            if(!$apiStatus['success']){
                $this->util->exitWithMessage($apiStatus['message']);
            }

            /** @var \App\Repository\ContentItemRepository $contentItemRepo */
            $contentItemRepo = $this->doctrine->getManager()->getRepository(ContentItem::class);

            /** @var \App\Repository\FileItemRepository $fileItemRepo */
            $fileItemRepo = $this->doctrine->getManager()->getRepository(FileItem::class);

            /* Step 1: Update overall course data, like name and account id */
            $lms->updateCourseData($course, $user);

            /* Step 2: Get list of updated content items */
            /* 2.1: Mark all existing content items and files in our database as inactive */
            $contentItemRepo->setCourseContentInactive($course);
            $fileItemRepo->setCourseFileItemsInactive($course);
            $this->doctrine->getManager()->flush();

            /* Update content items from LMS.
              1. ContentItems that are in our database but no longer in the LMS remain 'inactive' and are not scanned.
              2. ContentItems that are in our database but older than the LMS's versions are re-downloaded.
              3. ContentItems that are in the LMS but not in our database are added to our database.
            */
            $contentItems = $lms->updateCourseContent($course, $user, $force, $progress);
            $output->writeln("Found " . count($contentItems) . " updated content items in the LMS.");

            $contentSections = $lms->getCourseSections($course, $user);

            /* Step 3: Delete issues for updated content items */
            $this->deleteContentItemIssues($contentItems);

            $output->writeln("Scanning ". count($contentItems) . " content items now...");
            /* Step 4: Process the updated content and link to report */
            $scannableItems = array_values(array_filter($contentItems, fn ($item) => $item->getBody() !== null && $item->getBody() !== ''));
            $progress?->__invoke('scanning', 0, count($scannableItems));
            $this->scanContentItems($scannableItems, $progress);

            $output->writeln("Updating report now...");
            /* Step 5: Update report from all active issues */
            $progress?->__invoke('reporting', 0, 0);
            $this->updateReport($course, $user, count($contentItems));

            /* Save last_updated date on course */
            $course->setLastUpdated($this->util->getCurrentTime());
            $course->setDirty(false);

            $this->doctrine->getManager()->flush();
        }
        catch (\Exception $e) {
            throw $e; // Rethrow the exception to be caught by the controller
        }
    }

    public function getCourseSections(Course $course, User $user)
    {
        $lms = $this->lmsApi->getLms($user);
        return $lms->getCourseSections($course, $user);
    }

    // Update report, or create new one for a new day
    public function updateReport(Course $course, User $user): Report
    {
        $issues = $potentialIssues = $issuesFixed = $issuesReviewed = $potentialIssuesFixed = $potentialIssuesReviewed = $filesReviewed = 0;
        $scanRules = [];

        /** @var \App\Entity\ContentItem[] $contentItems */
        $contentItems = $course->getContentItems();

        foreach ($contentItems as $contentItem) {
            /** @var \App\Entity\Issue[] $contentIssues */
            $contentIssues = $contentItem->getIssues()->toArray();

            foreach ($contentIssues as $issue) {
                $isIssue = Issue::$issueError === $issue->getType();

                if (Issue::$issueStatusFixed === $issue->getStatus()) {
                    if ($isIssue) {
                        $issuesFixed++;
                    } else {
                        $potentialIssuesFixed++;
                    }
                } else if (Issue::$issueStatusResolved === $issue->getStatus()) {
                    if ($isIssue) {
                        $issuesReviewed++;
                    } else {
                        $potentialIssuesReviewed++;
                    }
                } else {
                    if ($isIssue) {
                        $issues++;
                    } else {
                        $potentialIssues++;
                    }
                }

                /* Scan rule data */
                $ruleId = $issue->getScanRuleId();
                if (!isset($scanRules[$ruleId])) {
                    $scanRules[$ruleId] = 0;
                }

                $scanRules[$ruleId]++;
            }
        }

        /** @var \App\Entity\FileItem[] $fileItems */
        $fileItems = $course->getFileItems();
        $unreviewedFiles = 0;
        foreach ($fileItems as $file) {
            if ($file->getReviewed()) {
                $filesReviewed++;
            }
            else {
                $unreviewedFiles++;
            }
        }

        $highestScanRule = '';
        if (!empty($scanRules)) {
            arsort($scanRules);
            $highestScanRule = (string) array_key_first($scanRules);
        }

        $output = new ConsoleOutput();
        $output->writeln(json_encode([
          'issues' => $issues,
          'potentialIssues' => $potentialIssues,
          'unreviewedFiles' => $unreviewedFiles,
        ]));
        $latestReport = $course->getLatestReport();
        $now = $this->util->getCurrentTime();

        if ($latestReport && ($now->format('m/d/y') === $latestReport->getCreated()->format('m/d/y'))) {
            $report = $latestReport;
        }
        else {
            $report = new Report();
            $report->setUser($user);
            $report->setCourse($course);
            $this->doctrine->getManager()->persist($report);
        }

        $report->setCreated($now);
        $report->setIssues($issues);
        $report->setIssuesFixed($issuesFixed);
        $report->setIssuesReviewed($issuesReviewed);
        $report->setPotentialIssues($potentialIssues);
        $report->setPotentialIssuesFixed($potentialIssuesFixed);
        $report->setPotentialIssuesReviewed($potentialIssuesReviewed);
        $report->setUnreviewedFiles($unreviewedFiles);
        $report->setReviewedFiles($filesReviewed);
        $report->setHighestScanRule($highestScanRule);
        // $report->setReady(false);
        // $report->setErrors($errors);
        // $report->setSuggestions($suggestions);
        // $report->setContentFixed($contentFixed);
        // $report->setContentResolved($contentResolved);
        // $report->setFilesReviewed($filesReviewed);
        // $report->setData(\json_encode([
        //   'scanRules' => $scanRules, 
        //   'scanCounts' => $scanCounts,
        //   'itemsScanned' => $itemsScannedCount,
        //   'versionNumber' => $this->version
        // ]));

        $this->doctrine->getManager()->flush();

        return $report;
    }


    // Performs scan on each Content Item.
    private function scanContentItems(array $contentItems, ?callable $progress = null)
    {
        $equalAccessReports = null;

        // Scan each update content item for issues
        /** @var \App\Entity\ContentItem $contentItem */

        $index = 0;
        $completed = 0;
        $total = count($contentItems);
        foreach ($contentItems as $contentItem) {
            if($contentItem->getBody() == null) {
              continue; // Skip content items that have no body
            }

            try {
                // Scan the content item with the scanner set in the environment.
                $report = $this->scanner->scanContentItem($contentItem, $equalAccessReports == null ? null : $equalAccessReports[$index++], $this->util);

                if ($report) {
                    // TODO: Do something with report errors
                    if (count($report->errors)) {
                        foreach ($report->errors as $error) {
                            $msg = $error . ', item = #' . $contentItem->getId();
                            $this->util->createMessage($msg, 'error', $contentItem->getCourse(), null, true);
                        }
                        throw new \RuntimeException('msg.sync.failed');
                    }

                    // Add Issues to report
                    foreach ($report->issues as $issue) {
                        if(isset($issue->isGeneric)) {
                          $this->createGenericIssue($issue, $contentItem);
                        }
                        else {
                          $this->createIssue($issue, $contentItem);
                        }
                    }
                } else {
                    throw new \RuntimeException('msg.sync.failed');
                }
                $completed++;
                $progress?->__invoke('scanning', $completed, $total);
            }
            catch (\Exception $e) {
                $this->util->createMessage($e->getMessage(), 'error', null, null, true);
                throw $e; // Rethrow the exception to be caught by the controller
            }
        }
        $this->doctrine->getManager()->flush();
    }

    public function createIssue($issue, ContentItem $contentItem)
    {
        $issueEntity = new Issue();
        $issueType = self::ISSUE_TYPE_ERROR;

        $issueType = $this->equalAccess->getIssueType($issue->getMetadata());
        // If the issue is a pass, we don't create an issue for it
        if($issueType == 'pass') {
            return null;
        }

        $issueEntity->setType($issueType);
        $issueEntity->setStatus(Issue::$issueStatusActive);
        $issueEntity->setContentItem($contentItem);
        $issueEntity->setScanRuleId($issue->getRuleId());
        $issueEntity->setHtml($issue->getHtml());
        $issueEntity->setPreviewHtml($issue->getPreview());
        $issueEntity->setMetadata($issue->getMetadata());

        $contentItem->addIssue($issueEntity);

        $this->doctrine->getManager()->persist($issueEntity);

        return $issueEntity;
    }

    public function createGenericIssue($issue, ContentItem $contentItem)
    {
        $issueEntity = new Issue();
        $meta = $contentItem->getCourse()->getInstitution()->getMetadata();
        $issueType = self::ISSUE_TYPE_ERROR;

        $issueType = $this->equalAccess->getIssueType($issue->metadata);
        $issueEntity->setType($issueType);
        $issueEntity->setStatus(Issue::$issueStatusActive);
        $issueEntity->setContentItem($contentItem);
        $issueEntity->setScanRuleId($issue->scanRuleId);
        $issueEntity->setHtml($issue->xpath);
        $issueEntity->setPreviewHtml('');
        $issueEntity->setMetadata($issue->metadata);

        $contentItem->addIssue($issueEntity);

        $this->doctrine->getManager()->persist($issueEntity);

        return $issueEntity;
    }

    public function deleteContentItemIssues($contentItems)
    {
        /** @var \App\Repository\IssueRepository $issueRepo */
        $issueRepo = $this->doctrine->getManager()->getRepository(Issue::class);

        foreach ($contentItems as $contentItem) {
            $issueRepo->deleteContentItemIssues($contentItem);
        }
    }

    public function updateFileItem($course, $user, $file)
    {
        $lms = $this->lmsApi->getLms($user);
        return $lms->updateFileItem($course, $file);

    }

    public function getMediaTracks($mediaId, $user)
    {
        $lms = $this->lmsApi->getLms($user);
        return $lms->getMediaTracks($mediaId, $user);
    }
}
