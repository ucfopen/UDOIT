package domain

import "time"

type Report struct {
	id              int64
	courseID        int64
	courseScanID    int64
	errorCount      int
	suggestionCount int
	fileCount       int
	itemsScanned    int
	scanRules       map[string]int
	filesTotal      int
	filesReviewed   int
	filesPending    int
	scannerVersion  string
	scannedBy       int64
	contentFixed    int
	contentResolved int
	createdAt       time.Time
	updatedAt       time.Time
}

func NewReport(
	courseID int64,
	courseScanID int64,
	errorCount int,
	suggestionCount int,
	fileCount int,
	itemsScanned int,
	scanRules map[string]int,
	filesTotal int,
	filesReviewed int,
	filesPending int,
	scannerVersion string,
	scannedBy int64,
	contentFixed int,
	contentResolved int,
) *Report {
	return &Report{
		courseID:        courseID,
		courseScanID:    courseScanID,
		errorCount:      errorCount,
		suggestionCount: suggestionCount,
		fileCount:       fileCount,
		itemsScanned:    itemsScanned,
		scanRules:       cloneRuleCounts(scanRules),
		filesTotal:      filesTotal,
		filesReviewed:   filesReviewed,
		filesPending:    filesPending,
		scannerVersion:  scannerVersion,
		createdAt:       time.Now(),
		updatedAt:       time.Now(),
		scannedBy:       scannedBy,
		contentFixed:    contentFixed,
		contentResolved: contentResolved,
	}
}

func RehydrateReport(
	id int64,
	courseID int64,
	courseScanID int64,
	errorCount int,
	suggestionCount int,
	fileCount int,
	itemsScanned int,
	scanRules map[string]int,
	filesTotal int,
	filesReviewed int,
	filesPending int,
	scannerVersion string,
	scannedBy int64,
	contentFixed int,
	contentResolved int,
) *Report {
	return &Report{
		id:              id,
		courseID:        courseID,
		courseScanID:    courseScanID,
		errorCount:      errorCount,
		suggestionCount: suggestionCount,
		fileCount:       fileCount,
		itemsScanned:    itemsScanned,
		scanRules:       cloneRuleCounts(scanRules),
		filesTotal:      filesTotal,
		filesReviewed:   filesReviewed,
		filesPending:    filesPending,
		scannerVersion:  scannerVersion,
		scannedBy:       scannedBy,
		contentFixed:    contentFixed,
		contentResolved: contentResolved,
	}
}

func RehydrateReportSummary(id, courseID, courseScanID int64, errorCount, suggestionCount, fileCount, itemsScanned int, scanRules map[string]int, filesTotal, filesReviewed, filesPending int, scannerVersion string, scannedBy int64, contentFixed, contentResolved int, createdAt, updatedAt time.Time) *Report {
	return &Report{
		id: id, courseID: courseID, courseScanID: courseScanID,
		errorCount: errorCount, suggestionCount: suggestionCount, fileCount: fileCount,
		itemsScanned: itemsScanned, scanRules: cloneRuleCounts(scanRules),
		filesTotal: filesTotal, filesReviewed: filesReviewed, filesPending: filesPending, scannerVersion: scannerVersion,
		scannedBy: scannedBy, contentFixed: contentFixed, contentResolved: contentResolved,
		createdAt: createdAt, updatedAt: updatedAt,
	}
}

func (r *Report) ID() int64 {
	return r.id
}

func (r *Report) CourseID() int64 {
	return r.courseID
}

func (r *Report) CourseScanID() int64 {
	return r.courseScanID
}

func (r *Report) ErrorCount() int {
	return r.errorCount
}

func (r *Report) SuggestionCount() int {
	return r.suggestionCount
}

func (r *Report) FileCount() int {
	return r.fileCount
}

func (r *Report) ItemsScanned() int         { return r.itemsScanned }
func (r *Report) ScanRules() map[string]int { return cloneRuleCounts(r.scanRules) }
func (r *Report) FilesTotal() int           { return r.filesTotal }
func (r *Report) FilesReviewed() int        { return r.filesReviewed }
func (r *Report) FilesPendingReview() int   { return r.filesPending }
func (r *Report) ScannerVersion() string    { return r.scannerVersion }

func (r *Report) ScannedBy() int64 {
	return r.scannedBy
}

func (r *Report) ContentFixed() int {
	return r.contentFixed
}

func (r *Report) ContentResolved() int {
	return r.contentResolved
}

func (r *Report) SetID(id int64) {
	r.id = id
}

func (r *Report) CreatedAt() time.Time {
	return r.createdAt
}

func (r *Report) UpdatedAt() time.Time {
	return r.updatedAt
}

func (r *Report) SetSummary(itemsScanned int, scanRules map[string]int, filesTotal, filesReviewed, filesPending int, scannerVersion string) {
	r.itemsScanned = itemsScanned
	r.scanRules = cloneRuleCounts(scanRules)
	r.filesTotal = filesTotal
	r.filesReviewed = filesReviewed
	r.filesPending = filesPending
	r.scannerVersion = scannerVersion
}

func cloneRuleCounts(counts map[string]int) map[string]int {
	cloned := make(map[string]int, len(counts))
	for rule, count := range counts {
		cloned[rule] = count
	}
	return cloned
}
