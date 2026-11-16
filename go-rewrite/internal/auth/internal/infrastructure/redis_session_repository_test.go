package infrastructure

import (
	"testing"
	"time"

	"rewritetest/internal/auth/internal/domain"
)

func TestSessionStorageDTOPreservesCourseID(t *testing.T) {
	createdAt := time.Now()
	expiresAt := createdAt.Add(time.Hour)
	session := domain.NewSession("session-1", 17, 7, 42, createdAt, expiresAt)
	dto := ToSessionStorageDTO(session)
	restored := FromSessionStorageDTO(session.ID(), dto)
	if restored.CourseID() != 42 {
		t.Fatalf("restored course ID = %d, want 42", restored.CourseID())
	}
}
