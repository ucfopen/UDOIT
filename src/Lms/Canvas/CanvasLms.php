<?php

namespace App\Lms\Canvas;

use App\Entity\ContentItem;
use App\Entity\Course;
use App\Entity\FileItem;
use App\Entity\Institution;
use App\Entity\User;
use App\Entity\UserSession;
use App\Lms\LmsInterface;
use App\Repository\ContentItemRepository;
use App\Repository\FileItemRepository;
use App\Services\LmsUserService;
use App\Services\SessionService;
use App\Services\UtilityService;
use Doctrine\ORM\EntityManagerInterface;
use Symfony\Bundle\SecurityBundle\Security;
use Symfony\Component\Console\Output\ConsoleOutput;

class CanvasLms implements LmsInterface
{
    private array $contentItemList = [];

    /** @var ContentItemRepository $contentItemRepo */
    private $contentItemRepo;

    /** @var FileItemRepository $fileItemRepo */
    private $fileItemRepo;

    /** @var EntityManagerInterface $entityManager */
    private $entityManager;

    /** @var UtilityService $util */
    private $util;

    /** @var Security $security */
    private $security;

    /** @var SessionService $sessionService */
    private $sessionService;

    public function __construct(
        ContentItemRepository $contentItemRepo,
        FileItemRepository $fileItemRepo,
        EntityManagerInterface $entityManager,
        UtilityService $util,
        Security $security,
        SessionService $sessionService,
    ) {
        $this->contentItemRepo = $contentItemRepo;
        $this->fileItemRepo = $fileItemRepo;
        $this->entityManager = $entityManager;
        $this->util = $util;
        $this->security = $security;
        $this->sessionService = $sessionService;
    }

    public function getId()
    {
        return 'canvas';
    }

    /**
     * ********************
     * LTI Authentication
     * ********************
     */

    public function getLtiAuthUrl($params)
    {
        $session = $this->sessionService->getSession();
        $baseUrl = !empty(getenv('JWK_BASE_URL')) ? getenv('JWK_BASE_URL') : $session->get('iss');
        $baseUrl = rtrim($baseUrl, '/');

        $queryStr = http_build_query($params);

        return "{$baseUrl}/api/lti/authorize_redirect?{$queryStr}";
    }

    public function getKeysetUrl()
    {
        $session = $this->sessionService->getSession();
        $baseUrl = !empty(getenv('JWK_BASE_URL')) ? getenv('JWK_BASE_URL') : $session->get('iss');
        $baseUrl = rtrim($baseUrl, '/');

        return "{$baseUrl}/api/lti/security/jwks";
    }

    public function saveTokenToSession($token) {}

    /**
     * ********************
     * OAuth Authentication
     * ********************
     */

    public function getOauthUri(Institution $institution, UserSession $session)
    {
        $query = [
            'client_id' => $institution->getApiClientId(),
            'scope' => $this->getScopes(),
            'response_type' => 'code',
            'redirect_uri' => LmsUserService::getOauthRedirectUri(),
            'state' => $session->getUuid(),
        ];
        $baseUrl = $this->util->getCurrentDomain();

        return "https://{$baseUrl}/login/oauth2/auth?" . http_build_query($query);
    }

    public function getOauthTokenUri(Institution $institution)
    {
        $baseUrl = $this->util->getCurrentDomain();
        if (!$baseUrl) {
            $baseUrl = $institution->getLmsDomain();
        }

        return "https://{$baseUrl}/login/oauth2/token";
    }


    public function testApiConnection(User $user)
    {
        $api_status = [];
        $apiKey = $user->getApiKey();

        $output = new ConsoleOutput();
        // Check if the API key exists
        if (empty($apiKey)) {
            $api_status['success'] = false;
            $api_status['message'] = "User does not have an API Key. Please refresh the page to try again or contact your adminstrator";
            return $api_status;
        } else {
            $url = 'users/self';
            $apiDomain = $this->getApiDomain($user);
            $apiToken = $this->getApiToken($user);

            $canvasApi = new CanvasApi($apiDomain, $apiToken);
            $response = $canvasApi->apiGet($url);

            $statusCode = $response->getStatusCode();
            if ($statusCode == 500) {
                $api_status['success'] = false;
                $api_status['message'] = "Something went wrong. Please refresh the page to try again or contact your adminstrator";
            } elseif ($statusCode == 404) {
                $api_status['success'] = false;
                $api_status['message'] = "User does not have an API Key. Please refresh the page to try again or contact your adminstrator";
            } elseif ($statusCode == 401) {
                $api_status['success'] = false;
                $api_status['message'] = "Failed to authenticate user";
            } else {
                $api_status['success'] = true;
                $api_status['message'] = "Successfully verified user.";
            }

        }

        return $api_status;
    }
    /**
     * ****************
     * Course Functions
     * ****************
     */

    private function saveOrUpdateContentItem($canvasApi, Course $course, $contentType, $content, $force, $parentLmsId = null)
    {
        $lmsContent = $this->normalizeLmsContent($course, $contentType, $content);
        if (!$lmsContent) {
            return;
        }

        if ($parentLmsId) {
            $lmsContent['parentLmsId'] = $parentLmsId;
        }

        $output = new ConsoleOutput();

        /* Check to see if the existing content item is already in the database and hasn't been updated since.
            The $force variable is used to force the full rescan, and skips the 'already exists' check */
        $contentItem = $this->contentItemRepo->findOneBy([
            'contentType' => $contentType,
            'lmsContentId' => $lmsContent['id'],
            'course' => $course,
        ]);
        $childContentItems = [];

        if (!$force && $contentItem) {
            if ($contentType === 'quiz') {
                
                    // get version number and associated question IDs from metadata
                    $metadata = json_decode($contentItem->getMetadata() ?? '{}', true);
                    $contentVersionNumber = $metadata['quizVersion'] ?? null;
                    $lmsVersionNumber = $lmsContent['version_number'] ?? null;
                    $questionIDs = $metadata['questionIDs'] ?? null;

                    if ($contentVersionNumber !== null 
                        && $contentVersionNumber === $lmsVersionNumber 
                        && $lmsContent['status'] === true
                        && is_array($questionIDs)) {

                            $quizQuestions = $questionIDs === [] ? [] : $this->contentItemRepo->findBy(
                                [
                                    'course' => $course,
                                    'contentType' => 'quiz_question',
                                    'lmsContentId' => $questionIDs,
                                ]
                            );

                            $foundIDs = [];

                            foreach ($quizQuestions as $question) {
                                $foundIDs[] = $question->getLmsContentId();
                            }

                            if (empty(array_diff($questionIDs, $foundIDs))) {
                                foreach ($quizQuestions as $question) {
                                    $question->setActive(true);
                                }
                                $contentItem->setActive(true);
                                return;
                            }         
                    }
            }

            $contentItemUpdated = $contentItem->getUpdated();
            $lmsUpdated = new \DateTime($lmsContent['updated'], UtilityService::$timezone);
            if ($contentItemUpdated == $lmsUpdated) {
                $contentItem->setActive(true);
                return;
            }
            $output->writeln('Content item already exists but is out of date. Updating ' . $contentType . ': ' . $lmsContent['title']);
        } else {
            $output->writeln('New content item - ' . $contentType . ': ' . $lmsContent['title']);
        }

        /* get page content */
        if ('page' === $contentType && $lmsContent["body"] === '') {
            $url = "courses/{$course->getLmsCourseId()}/pages/{$lmsContent['id']}";
            $pageResponse = $canvasApi->apiGet($url);
            $pageObj = $pageResponse->getContent();

            if (!empty($pageObj['body'])) {
                $lmsContent['body'] = $pageObj['body'];
            }
        }

        if (!$contentItem) {
            $contentItem = new ContentItem();
            $metadata = $parentLmsId ? ['parentLmsId' => $parentLmsId] : [];

            $contentItem->setCourse($course)
                ->setLmsContentId($lmsContent['id'])
                ->setActive(true)
                ->setContentType($contentType)
                ->setMetadata(json_encode($metadata));
            $this->entityManager->persist($contentItem);
        }

        // some content types don't have an updated date, so we'll compare content
        // to find out if content has changed.
        if (in_array($contentType, ['syllabus', 'discussion_topic', 'announcement', 'quiz'])) {
            if ($contentItem->getBody() === $lmsContent['body']) {
                if ($contentItem->getUpdated()) {
                    $lmsContent['updated'] = $contentItem->getUpdated()->format('c');
                }
            }
        }

        $contentItem->update($lmsContent);
        $this->contentItemList[] = $contentItem;

        if (in_array($contentType, ['quiz'])) {
            $url = $this->getCourseContentItemUrls($course->getLmsCourseId(), $contentType, $lmsContent['id']);
            $quizResponse = $canvasApi->apiGet($url);
            $quizQuestions = $quizResponse->getContent();
            foreach ($quizQuestions as $question) {
                $this->saveOrUpdateContentItem($canvasApi, $course, 'quiz_question', $question, $force, $lmsContent['id']);
            }

            $metadata = json_decode($contentItem->getMetadata() ?? '{}', true);

            if (!is_array($metadata)) {
                $metadata = [];
            }

            $questionIDs = array_column($quizQuestions, 'id');

            $metadata['quizVersion'] = $lmsContent['version_number'] ?? null;
            $metadata['questionIDs'] = $questionIDs;
            $contentItem->setMetadata(json_encode($metadata, JSON_THROW_ON_ERROR));
        }
    }

    public function listAccountCourses(User $actingUser, int|string $rootAccountId, array $subAccountIds, ?int $termId = null, int $perPage = 100): array
    {
        $apiDomain = $this->getApiDomain($actingUser);
        $apiToken  = $this->getApiToken($actingUser);

        $canvasApi = new CanvasApi($apiDomain, $apiToken);

        // Build base parameters
        $params = [
            'per_page' => $perPage,
        ];
        if ($termId !== null) {
            $params['enrollment_term_id'] = $termId;
        }

        // Build query string
        $queryParts = [];
        foreach ($params as $key => $value) {
            $queryParts[] = urlencode($key) . '=' . urlencode($value);
        }

        // Add include[] parameters manually
        $includes = ['teachers', 'term', 'account_name', 'total_students'];
        foreach ($includes as $include) {
            $queryParts[] = 'include[]=' . urlencode($include);
        }

        // Add by_subaccounts[] parameters manually
        if (!empty($subAccountIds)) {
            foreach ($subAccountIds as $subId) {
                $queryParts[] = 'by_subaccounts[]=' . urlencode($subId);
            }
        }

        $url = "accounts/{$rootAccountId}/courses?" . implode('&', $queryParts);

        $resp = $canvasApi->apiGet($url);
        if (!$resp) {
            return [];
        }
        if ($resp->getErrors()) {
            return [];
        }

        $content = (array) $resp->getContent();

        return $content;

    }

    public function getCourseTeachers(User $actingUser, int|string $lmsCourseId): array
    {
        $apiDomain = $this->getApiDomain($actingUser);
        $apiToken  = $this->getApiToken($actingUser);
        $canvasApi = new CanvasApi($apiDomain, $apiToken);

        // Primary: Enrollments with user object included
        $url = "courses/{$lmsCourseId}/enrollments?type[]=TeacherEnrollment&state[]=active&include[]=user";
        $resp = $canvasApi->apiGet($url);

        if (!$resp->getErrors()) {
            $out = [];
            foreach ($resp->getContent() as $enr) {
                if (!empty($enr['user'])) {
                    $u = $enr['user'];
                    $out[] = [
                        'id'   => (string) $u['id'],                         // lms_user_id
                        'name' => $u['name'] ?? ($u['short_name'] ?? null), // display_name
                    ];
                }
            }
            return $out;
        }

        // Fallback: users-in-course filtered to teachers
        $fallback = "courses/{$lmsCourseId}/users?enrollment_type[]=teacher";
        $resp = $canvasApi->apiGet($fallback);
        if ($resp->getErrors()) {
            throw new \Exception('msg.sync.error.api');
        }

        $out = [];
        foreach ($resp->getContent() as $u) {
            $out[] = [
                'id'   => (string) $u['id'],
                'name' => $u['name'] ?? ($u['short_name'] ?? null),
            ];
        }
        return $out;
    }

    public function updateCourseData(Course $course, User $user)
    {
        $url = "courses/{$course->getLmsCourseId()}?include[]=term";
        $apiDomain = $this->getApiDomain($user);
        $apiToken = $this->getApiToken($user);

        $canvasApi = new CanvasApi($apiDomain, $apiToken);
        $response = $canvasApi->apiGet($url);

        if (!$response) {
            throw new \Exception('msg.sync.error.connection');
        }

        if (!empty($response->getErrors())) {
            foreach ($response->getErrors() as $error) {
                $this->util->createMessage($error['message'], 'error', $course, $user);
            }
            throw new \Exception('msg.sync.error.api');
            return;
        }
        $content = $response->getContent();

        $course->setTitle($content['name']);
        $course->setActive(true);

        $this->entityManager->flush();
    }

    // Get content from Canvas and update content items
    public function updateCourseContent(Course $course, User $user, $force = false): array
    {
        $output = new ConsoleOutput();
        $this->contentItemList = [];
        $courseId = $course->getLmsCourseId();
        $urls = $this->getCourseContentUrls($courseId);
        $apiDomain = $this->getApiDomain($user);
        $apiToken = $this->getApiToken($user);

        $canvasApi = new CanvasApi($apiDomain, $apiToken);
        $scanFails = 0;

        foreach ($urls as $contentType => $url) {
            $response = $canvasApi->apiGet($url);
            $statusCode = $response->getStatusCode();

            if (!$statusCode || $statusCode != 200 || $response->getErrors()) {
                $scanFails += 1;
                continue; // Continue to onto next content item if we failed to get a status code
            } else {
                if ('syllabus' === $contentType) {
                    $contentList = [$response->getContent()];
                } else {
                    $contentList = $response->getContent();
                }

                foreach ($contentList as $content) {
                    if ('file' === $contentType) {
                        if (in_array($content['mime_class'], $this->util->getUnscannableFileMimeClasses())) {
                            $this->updateFileItem($course, $content);
                            continue;
                        }
                    }

                    /* Quizzes should not be counted as assignments */
                    if (('assignment' === $contentType) && isset($content['quiz_id'])) {
                        continue;
                    }
                    /* Discussion topics set as assignments should be skipped */
                    if (('assignment' === $contentType) && isset($content['discussion_topic'])) {
                        continue;
                    }
                    $this->saveOrUpdateContentItem($canvasApi, $course, $contentType, $content, $force);
                }
            }
        }
        if ($scanFails > 0) {
            $this->util->createMessage('Failed to fetch {$scanFails} from LMS. Please try to rescan the course to account for all issues.', 'error', $course, $user);
        }
        // push any updates made to content items to DB
        $this->entityManager->flush();
        return $this->contentItemList;
    }

    public function getCourseSections(Course $course, User $user)
    {
        $sections = [];
        $lmsCourseId = $course->getLmsCourseId();
        $apiDomain = $this->getApiDomain($user);
        $apiToken = $this->getApiToken($user);

        $canvasApi = new CanvasApi($apiDomain, $apiToken);
        $urls = $this->getCourseContentUrls($lmsCourseId);

        $sectionUrl = $urls['module'];
        $response = $canvasApi->apiGet($sectionUrl);

        if ($response->getErrors()) {
            $this->util->createMessage('Error retrieving content. Failed API Call: ' . $url, 'error', $course, $user);
            throw new \Exception('msg.sync.error.api');
        } else {
            $contentList = $response->getContent();

            foreach ($contentList as $content) {
                $formattedSection = [];
                $formattedSection['id'] = $content['id'];
                $formattedSection['url'] = $this->getCourseUrl($course, $user) . '/modules#' . $content['id'];
                $formattedSection['title'] = $content['name'];
                $formattedSection['status'] = $content['published'];
                $formattedSection['items'] = [];

                if (isset($content['items'])) {
                    foreach ($content['items'] as $item) {
                        $formattedSection['items'][] = $item;
                    }
                } else {
                    $itemUrl = $sectionUrl . '/' . $content['id'] . '/items';
                    $itemApi = new CanvasApi($apiDomain, $apiToken);
                    $itemResponse = $itemApi->apiGet($itemUrl);

                    if ($itemResponse->getErrors()) {
                        $this->util->createMessage('Error retrieving content. Failed API Call: ' . $url, 'error', $course, $user);
                        throw new \Exception('msg.sync.error.api');
                    } else {
                        $itemList = $itemResponse->getContent();
                        if (isset($itemList)) {
                            foreach ($itemList as $item) {
                                $formattedSection['items'][] = $item;
                            }
                        }
                    }
                }
                $sections[] = $formattedSection;
            }
        }
        return $sections;
    }

    public function updateFileItem(Course $course, $file)
    {
        $output = new ConsoleOutput();
        $fileItem = $this->fileItemRepo->findOneBy([
            'lmsFileId' => $file['id'],
            'course' => $course,
        ]);

        if (!$fileItem) {
            $output->writeln('New file item: ' . $file['display_name'] . ' Type: ' . $file['mime_class']);
            $fileItem = new FileItem();
            $fileItem->setCourse($course)
                ->setFileName($file['display_name'])
                ->setFileType($file['mime_class'])
                ->setLmsFileId($file['id'])
                ->setDownloadUrl($file['url'])
                ->setActive(true);
            $this->entityManager->persist($fileItem);
        }

        $domainName = $course->getInstitution()->getLmsDomain();
        $lmsUrl = "https://{$domainName}/courses/{$course->getLmsCourseId()}/files?preview={$file['id']}";
        $fileItem->setLmsUrl($lmsUrl);

        // normalize file keys
        $file['fileName'] = $file['display_name'];
        $file['fileType'] = $file['mime_class'];
        $file['status'] = !$file['locked'];
        $file['fileSize'] = $file['size'];
        $file['updated'] = $file['updated_at'];

        $fileItem->update($file);
        $this->entityManager->flush();

        return $fileItem;
    }

    public function batchDeleteContent($paths) {
        $user = $this->security->getUser();
        $apiDomain = $this->getApiDomain($user);
        $apiToken = $this->getApiToken($user);

        $canvasApi = new CanvasApi($apiDomain, $apiToken);

        return $canvasApi->apiDeleteBatch($paths);

    }

    public function updateContentItem(ContentItem $contentItem)
    {
        $user = $this->security->getUser();
        $apiDomain = $this->getApiDomain($user);
        $apiToken = $this->getApiToken($user);
        $url = $this->getContentTypeUrl($contentItem);
        $contentType = $contentItem->getContentType();

        $canvasApi = new CanvasApi($apiDomain, $apiToken);

        $response = $canvasApi->apiGet($url);

        if ($response->getErrors()) {
            $log = '';
            foreach ($response->getErrors() as $err) {
                $log .= ' | Msg: ' . $err;
            }

            $this->util->createMessage('Error retrieving content. Please try again.', 'error', $contentItem->getCourse(), $user);
            $this->util->createMessage($log, 'error', $contentItem->getCourse(), $user, true);
            throw new \Exception('msg.sync.error.api');
        } else {
            $apiContent = $response->getContent();
            $lmsContent = $this->normalizeLmsContent($contentItem->getCourse(), $contentType, $apiContent);

            /* get HTML file content */
            if ('file' === $contentType) {
                if ('html' === $apiContent['mime_class']) {
                    $lmsContent['body'] = file_get_contents($apiContent['url']);
                }
            }

            $contentItem->update($lmsContent);
            $this->entityManager->flush();
        }
    }

    public function postContentItem(ContentItem $contentItem)
    {
        $user = $this->security->getUser();
        $apiDomain = $this->getApiDomain($user);
        $apiToken = $this->getApiToken($user);
        $url = $this->getContentTypeUrl($contentItem);
        $canvasApi = new CanvasApi($apiDomain, $apiToken);
        $options = $this->createLmsPostOptions($contentItem);

        if ('file' === $contentItem->getContentType()) {
            // Save file to temp folder
            $filepath = $this->util->getTempPath() . '/content.' . $contentItem->getId() . '.html';
            $success = file_put_contents($filepath, $contentItem->getBody());

            if (!$success) {
                $this->util->createMessage(
                    'Content failed to save locally. Please contact an administrator.',
                    'error',
                    $contentItem->getCourse()
                );
                throw new \Exception('msg.sync.error.local_save');
                return;
            }

            $fileResponse = $canvasApi->apiFilePost($url, $options, $filepath, $contentItem->getTitle());
            $fileObj = $fileResponse->getContent();

            if (isset($fileObj['id'])) {
                $contentItem->setLmsContentId($fileObj['id']);
                $this->entityManager->flush();
            }

            return $fileResponse;
        }

        return $canvasApi->apiPut($url, ['body' => $options]);
    }

    public function postContentItemNoIssue($contentOptions, $sectionOptions)
    {
        $output = new ConsoleOutput();
        $user = $this->security->getUser();
        $apiDomain = $this->getApiDomain($user);
        $apiToken = $this->getApiToken($user);
        $canvasApi = new CanvasApi($apiDomain, $apiToken);

        $paths = [];
        $options = [];

        $sectionPaths = [];
        $sectionOptionsBuild = [];
        $deletePaths = [];
        foreach ($contentOptions as $option) {
            $paths[] = $option['contentUrl'];
            $options[] = $this->createLmsPostOptionsWithHtml($option['contentType'], $option['fullPageHtml']);
        }

        foreach ($sectionOptions as $sectionOption) {
            $courseId = $sectionOption['courseId'];
            $moduleId = $sectionOption['moduleId'];
            $itemId = $sectionOption['itemid'];
            $sectionPaths[] = "courses/{$courseId}/modules/{$moduleId}/items";
            $deletePaths[] = "courses/{$courseId}/modules/{$moduleId}/items/{$itemId}";
            $sectionOptionsBuild[] = $this->sectionFilePostOption($sectionOption);
        }



        $responses = $canvasApi->apiPutBatch($paths, $options);
        $sectionPostResponse = $canvasApi->apiPostBatch($sectionPaths, $sectionOptionsBuild);
        $sectionDeleteResponse = $canvasApi->apiDeleteBatch($deletePaths);
        $normalizedResponses = [];
        foreach($responses as $response){
            $contentItem = $this->contentItemRepo->findOneBy([
                'contentType' => $response['type'],
                'lmsContentId' => $response['id'],
            ]);
            if($contentItem){
                $normalizedContent = [];
                if($response['status'] == 200){
                    $lmsContentNew = json_decode(json_encode($response['content']), true);
                    if ($response['type'] == 'syllabus') {
                        $lmsContentNew['syllabus_body'] = $option['fullPageHtml'];
                    }
                    $normalizedContent = $this->normalizeLmsContent($contentItem->getCourse(), $response['type'], $lmsContentNew);
                    $contentItem->update($normalizedContent);
                    $this->entityManager->flush();
                }
                $normalizedResponse = [
                    'content' => $normalizedContent,
                    'id' => $contentItem->getId(),
                    'status' => $response['status'],
                    'type' => $response['type']
                ];
                $normalizedResponses[] = $normalizedResponse;
            }
        }

        foreach ($sectionPostResponse as $secPostRsp) {
            $normalizedResponse = [
                'content' => $secPostRsp['content'],
                'id' => $secPostRsp['id'],
                'status' => $secPostRsp['status'],
                'type' => 'section',
            ];
            $normalizedResponses[] = $normalizedResponse;
        }

        return $normalizedResponses;
    }

    public function postFileItem(FileItem $file, string $newFileName)
    {
        $output = new ConsoleOutput();
        $user = $this->security->getUser();
        $apiDomain = $this->getApiDomain($user);
        $apiToken = $this->getApiToken($user);
        $canvasApi = new CanvasApi($apiDomain, $apiToken);
        $url = "courses/{$file->getCourse()->getLmsCourseId()}/files/{$file->getLmsFileId()}";
        $filepath = $this->util->getTempPath() . '/file.' . $file->getId();
        $options = [
            'postUrl' => "courses/{$file->getCourse()->getLmsCourseId()}/files",
        ];

        $output->writeln("Posting file to LMS: " . $url . " with file path: " . $filepath);
        $fileResponse = $canvasApi->apiFilePost($url, $options, $filepath, $newFileName);


        return $fileResponse;
    }

    public function deleteFileItem(FileItem $file)
    {
        $output = new ConsoleOutput();
        $user = $this->security->getUser();
        $apiDomain = $this->getApiDomain($user);
        $apiToken = $this->getApiToken($user);
        $canvasApi = new CanvasApi($apiDomain, $apiToken);

        $deleteUrl = 'files/' . $file->getLmsFileId();
        $deleteResponse = $canvasApi->apiDelete($deleteUrl);

        return $deleteResponse;
    }

    public function getCourseUrl(Course $course, User $user)
    {
        $domain = $this->getApiDomain($user);

        return "https://{$domain}/courses/{$course->getLmsCourseId()}";
    }

    public function getMediaTracks($mediaId, User $user) {
        $apiDomain = $this->getApiDomain($user);
        $apiToken = $this->getApiToken($user);
        $canvasApi = new CanvasApi($apiDomain, $apiToken);

        $url = "media_objects/{$mediaId}/media_tracks?include[]=content";
        $response = $canvasApi->apiGet($url);
        $content = $response->getContent();

        return $content;
    }

    public function setMediaTracks($mediaId, $tracks, User $user) {
        $output = new ConsoleOutput();
        $output->writeln("Tracks: " . json_encode($tracks));
        $apiDomain = $this->getApiDomain($user);
        $apiToken = $this->getApiToken($user);
        $canvasApi = new CanvasApi($apiDomain, $apiToken);

        $options = [
            'body' => json_encode($tracks),
            'headers' => ['Content-Type' => 'application/json']
        ];
        $url = "media_objects/{$mediaId}/media_tracks?include[]=content";
        $response = $canvasApi->apiPut($url, $options);
        $content = $response->getContent();

        return $content;
    }

    /**
     * ******************
     * Account Functions
     * ******************
     */

    public function getAccountData(User $user, $accountId = null)
    {
        $session = $this->sessionService->getSession();

        if (!$accountId) {
            $accountId = $session->get('lms_account_id');
        }

        $accounts = $session->get("accounts{$accountId}", []);

        if (!$accounts) {
            $topAcct = $this->getAccountInfo($user, $accountId);
            $accounts[$accountId] = [
                'id' => $topAcct['id'],
                'name' => $topAcct['name'],
                'parentId' => $topAcct['parent_account_id'],
            ];

            $subaccounts = $this->getSubAccounts($user, $accountId);
            usort($subaccounts, [$this, 'sortSubAccounts']);

            foreach ($subaccounts as $sub) {
                $accounts[$sub['id']] = [
                    'id' => $sub['id'],
                    'name' => $sub['name'],
                    'parentId' => $sub['parent_account_id'],
                ];
            }

            $session->set("accounts{$accountId}", $accounts);
        }

        return $accounts;
    }

    public function getAccountTerms(User $user)
    {
        $session = $this->sessionService->getSession();
        $terms = $session->get("terms", []);

        if (empty($terms)) {
            $url = "accounts/self/terms";
            $apiDomain = $this->getApiDomain($user);
            $apiToken = $this->getApiToken($user);

            $canvasApi = new CanvasApi($apiDomain, $apiToken);
            $response = $canvasApi->apiGet($url);

            if (!$response || !empty($response->getErrors())) {
                foreach ($response->getErrors() as $error) {
                    $this->util->createMessage($error, 'error', null, $user);
                }
                return;
            }

            $content = $response->getContent();

            if (isset($content['enrollment_terms'])) {
                foreach ($content['enrollment_terms'] as $term) {
                    $terms[$term['id']] = $term;
                }
            }

            $session->set("terms", $terms);
        }

        return $terms;
    }

    public function getContentTypes()
    {
        return [
            'announcement',
            'assignment',
            'discussion_topic',
            'file',
            'page',
            'quiz',
            'syllabus',
        ];
    }

    /**********************
     * PROTECTED FUNCTIONS
     **********************/

    protected function getAccountInfo(User $user, $accountId)
    {
        $url = "accounts/{$accountId}";
        $apiDomain = $this->getApiDomain($user);
        $apiToken = $this->getApiToken($user);

        $canvasApi = new CanvasApi($apiDomain, $apiToken);
        $response = $canvasApi->apiGet($url);

        if (!$response || !empty($response->getErrors())) {
            foreach ($response->getErrors() as $error) {
                $this->util->createMessage($error, 'error', null, $user);
            }
            return;
        }

        return $response->getContent();
    }

    protected function getSubAccounts(User $user, $accountId)
    {
        $url = "accounts/{$accountId}/sub_accounts?recursive=true";
        $apiDomain = $this->getApiDomain($user);
        $apiToken = $this->getApiToken($user);

        $canvasApi = new CanvasApi($apiDomain, $apiToken);
        $response = $canvasApi->apiGet($url);

        if (!$response || !empty($response->getErrors())) {
            foreach ($response->getErrors() as $error) {
                $this->util->createMessage($error, 'error', null, $user);
            }
            return;
        }

        return $response->getContent();
    }

    protected function sectionFilePostOption($sectionOption)
    {
        $option = [];
        $option = [
            'module_item' => [
                'title' => $sectionOption['fileName'],
                'type' => 'File',
                'content_id' => $sectionOption['fileId'],
                'position' => $sectionOption['position'],
                'indent' => $sectionOption['indent'],
            ],
        ];
        return $option;
    }

    protected function createLmsPostOptions(ContentItem $contentItem)
    {
        $options = [];
        $contentType = $contentItem->getContentType();
        $html = $contentItem->getBody();

        switch ($contentType) {
            case 'syllabus':
                $options['course[syllabus_body]'] = $html;
                break;

            case 'page':
                $options['wiki_page[body]'] = $html;
                break;

            case 'assignment':
                $options['assignment[description]'] = $html;
                break;

            case 'discussion_topic':
            case 'announcement':
                $options['message'] = $html;
                break;

            case 'file':
                $lmsCourseId = $contentItem->getCourse()->getLmsCourseId();
                $options['postUrl'] = "courses/{$lmsCourseId}/files";
                $options['body'] = $html;
                break;

            case 'quiz':
                $options['quiz[description]'] = $html;
                break;

            case 'quiz_question':
                $options['question[question_text]'] = $html;
                break;
        }

        return $options;
    }

    protected function createLmsPostOptionsWithHtml($type, $fullPageHtml)
    {
        $options = [];
        switch($type){
            case('syllabus'):
                $options = [
                    'course' => [
                        'syllabus_body' => $fullPageHtml,
                    ],
                ];
                break;
            case('page'):
                $options = [
                    'wiki_page' => [
                        'body' => $fullPageHtml,
                    ],
                ];
                break;
            case ('assignment'):
                $options = [
                    'assignment' => [
                        'description' => $fullPageHtml,
                    ],
                ];
                break;
            case ('quiz'):
                $options = [
                    'quiz' => [
                        'description' => $fullPageHtml,
                    ],
                ];
                break;
            case ('announcement'):
            case ('discussion_topic'):
                $options = [
                    'message' => $fullPageHtml,
                ];
                break;
            case ('quiz_question'):
                $options = [
                    'question' => [
                        'question_text' => $fullPageHtml,
                    ],
                ];
                break;
            default:
                break;
        }
        return $options;
    }

    protected function getContentTypeUrl(ContentItem $contentItem)
    {
        $contentType = $contentItem->getContentType();
        $lmsCourseId = $contentItem->getCourse()->getLmsCourseId();
        $lmsContentId = $contentItem->getLmsContentId();
        $parentLmsId = $contentItem->getParentLmsId();

        $lmsContentTypeUrls = [
            'announcement' => "courses/{$lmsCourseId}/discussion_topics/{$lmsContentId}",
            'assignment' => "courses/{$lmsCourseId}/assignments/{$lmsContentId}",
            'discussion_topic' => "courses/{$lmsCourseId}/discussion_topics/{$lmsContentId}",
            'file' => "courses/{$lmsCourseId}/files/{$lmsContentId}",
            'module' => "courses/{$lmsCourseId}/modules/{$lmsContentId}",
            'page' => "courses/{$lmsCourseId}/pages/{$lmsContentId}",
            'quiz' => "courses/{$lmsCourseId}/quizzes/{$lmsContentId}",
            'quiz_question' => "courses/{$lmsCourseId}/quizzes/{$parentLmsId}/questions/{$lmsContentId}",
            'syllabus' => "courses/{$lmsCourseId}?include[]=syllabus_body",
        ];

        return $lmsContentTypeUrls[$contentType];
    }

    protected function normalizeLmsContent(Course $course, $contentType, $lmsContent)
    {
        $out = [];
        $domainName = $course->getInstitution()->getLmsDomain();
        $baseUrl = "https://{$domainName}/courses/{$course->getLmsCourseId()}";

        $output = new ConsoleOutput();

        switch ($contentType) {
            case 'syllabus':
                $out['id'] = $lmsContent['id'];
                $out['title'] = $lmsContent['name'];
                $out['updated'] = 'now';
                $out['status'] = false;
                $out['url'] = "{$baseUrl}/assignments/syllabus";

                if (array_key_exists('syllabus_body', $lmsContent)) {
                    $out['body'] = $lmsContent['syllabus_body'];
                    $out['status'] = true;
                }

                break;

            case 'page':
                $out['id'] = $lmsContent['url'];
                $out['title'] = $lmsContent['title'];
                $out['updated'] = $lmsContent['updated_at'];
                $out['body'] = (!empty($lmsContent['body'])) ? $lmsContent['body'] : '';
                $out['status'] = $lmsContent['published'];
                $out['url'] = "{$baseUrl}/pages/{$lmsContent['url']}";

                break;

            case 'assignment':
                $out['id'] = $lmsContent['id'];
                $out['title'] = $lmsContent['name'];
                $out['updated'] = $lmsContent['updated_at'];
                $out['body'] = $lmsContent['description'];
                $out['status'] = $lmsContent['published'];
                $out['url'] = "{$baseUrl}/assignments/{$lmsContent['id']}";

                break;

            case 'discussion_topic':
            case 'announcement':
                $out['id'] = $lmsContent['id'];
                $out['title'] = $lmsContent['title'];
                $out['updated'] = 'now';
                $out['body'] = $lmsContent['message'];
                $out['status'] = $lmsContent['published'];
                $out['url'] = "{$baseUrl}/discussion_topics/{$lmsContent['id']}";

                break;

            case 'file':
                if ('html' !== $lmsContent['mime_class']) {
                    break;
                }

                $out['id'] = $lmsContent['id'];
                $out['title'] = $lmsContent['display_name'];
                $out['updated'] = $lmsContent['updated_at'];
                $out['body'] = '';
                $out['status'] = !$lmsContent['hidden'];
                $out['url'] = "{$baseUrl}/files?preview={$lmsContent['id']}";

                if (isset($lmsContent['mime_class'])) {
                    $out['fileType'] = $lmsContent['mime_class'];
                }

                break;

            case 'quiz':
                $out['id'] = $lmsContent['id'];
                $out['title'] = $lmsContent['title'];
                $out['updated'] = 'now';
                $out['version_number'] = $lmsContent['version_number'];
                $out['body'] = $lmsContent['description'];
                $out['status'] = $lmsContent['published'];
                $out['url'] = "{$baseUrl}/quizzes/{$lmsContent['id']}";

                break;

            case 'quiz_question':
                $out['id'] = $lmsContent['id'];
                $out['title'] = $lmsContent['question_name'];
                $out['updated'] = 'now';
                $out['body'] = $lmsContent['question_text'];
                $out['status'] = true;
                $out['url'] = "{$baseUrl}/quizzes/{$lmsContent['quiz_id']}/questions/{$lmsContent['id']}";

                break;
        }

        return $out;
    }

    protected function getCourseContentUrls($courseId)
    {
        return [
            'syllabus' =>           "courses/{$courseId}?include[]=syllabus_body",
            'announcement' =>       "courses/{$courseId}/discussion_topics?only_announcements=true",
            'assignment' =>         "courses/{$courseId}/assignments",
            'discussion_topic' =>   "courses/{$courseId}/discussion_topics",
            'file' =>               "courses/{$courseId}/files",
            'module' =>             "courses/{$courseId}/modules?include[]=items",
            'page' =>               "courses/{$courseId}/pages?include[]=body",
            'quiz' =>               "courses/{$courseId}/quizzes",
        ];
    }

    protected function getCourseContentItemUrls($courseId, $contentType, $lmsContentId)
    {
        $lmsContentTypeUrls = [
            'discussion_topic' => "courses/{$courseId}/discussion_topics/{$lmsContentId}/entries",
            'quiz' => "courses/{$courseId}/quizzes/{$lmsContentId}/questions",
        ];

        return $lmsContentTypeUrls[$contentType];
    }

    protected function getScopes()
    {
        $scopes = [
            // Accounts
            'url:GET|/api/v1/accounts',
            'url:GET|/api/v1/accounts/:id',
            'url:GET|/api/v1/accounts/:account_id/courses',
            'url:GET|/api/v1/accounts/:account_id/sub_accounts',

            // Announcements
            'url:GET|/api/v1/announcements',

            // Assignments
            'url:GET|/api/v1/courses/:course_id/assignments',
            'url:GET|/api/v1/courses/:course_id/assignments/:id',
            'url:PUT|/api/v1/courses/:course_id/assignments/:id',

            // Courses
            'url:GET|/api/v1/courses/:id',
            'url:PUT|/api/v1/courses/:id',
            'url:GET|/api/v1/courses/:course_id/users',
            'url:POST|/api/v1/courses/:course_id/files',

            // Discussion Topics
            'url:GET|/api/v1/courses/:course_id/discussion_topics',
            'url:GET|/api/v1/courses/:course_id/discussion_topics/:topic_id',
            'url:PUT|/api/v1/courses/:course_id/discussion_topics/:topic_id',

            // Enrollment Terms
            'url:GET|/api/v1/accounts/:account_id/terms',
            
            // Enrollments
            'url:GET|/api/v1/courses/:course_id/enrollments',

            // Files
            'url:GET|/api/v1/courses/:course_id/files',
            'url:GET|/api/v1/courses/:course_id/files/:id',

            // Media Objects
            'url:GET|/api/v1/media_objects/:media_object_id/media_tracks',
            'url:PUT|/api/v1/media_objects/:media_object_id/media_tracks',

            // Modules
            'url:GET|/api/v1/courses/:course_id/modules',
            'url:GET|/api/v1/courses/:course_id/modules/:id',
            'url:PUT|/api/v1/courses/:course_id/modules/:id',
            'url:GET|/api/v1/courses/:course_id/modules/:module_id/items',
            'url:GET|/api/v1/courses/:course_id/modules/:module_id/items/:id',
            'url:PUT|/api/v1/courses/:course_id/modules/:module_id/items/:id',

            // Pages
            'url:GET|/api/v1/courses/:course_id/pages',
            'url:GET|/api/v1/courses/:course_id/pages/:url_or_id',
            'url:PUT|/api/v1/courses/:course_id/pages/:url_or_id',

            // Quiz Questions
            'url:GET|/api/v1/courses/:course_id/quizzes/:quiz_id/questions',
            'url:GET|/api/v1/courses/:course_id/quizzes/:quiz_id/questions/:id',
            'url:PUT|/api/v1/courses/:course_id/quizzes/:quiz_id/questions/:id',

            // Quizzes
            'url:GET|/api/v1/courses/:course_id/quizzes',
            'url:GET|/api/v1/courses/:course_id/quizzes/:id',
            'url:PUT|/api/v1/courses/:course_id/quizzes/:id',

            // Users
            'url:GET|/api/v1/users/:id',
        ];

        return implode(' ', $scopes);
    }

    protected function getApiDomain(User $user)
    {
        $institution = $user->getInstitution();

        return $institution->getLmsDomain();
    }

    protected function getApiToken(User $user)
    {
        return $user->getApiKey();
    }

    protected function sortSubAccounts($a, $b)
    {
        return ($a['id'] > $b['id']) ? 1 : -1;
    }
}
