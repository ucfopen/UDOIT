package realtime

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	sharedAuth "rewritetest/internal/shared/auth"

	"github.com/gin-gonic/gin"
)

type testAuthenticator struct {
	principal sharedAuth.Principal
	status    int
}

func (a testAuthenticator) WithAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if a.status != 0 {
			c.AbortWithStatus(a.status)
			return
		}
		sharedAuth.SetPrincipal(c, a.principal)
		c.Next()
	}
}

func TestBrokerPublishesOnlyToSubscribersInTenant(t *testing.T) {
	b := newBroker()
	first, unsubscribeFirst := b.subscribe(topic(7, 17))
	defer unsubscribeFirst()
	second, unsubscribeSecond := b.subscribe(topic(7, 18))
	defer unsubscribeSecond()
	otherTenant, unsubscribeOtherTenant := b.subscribe(topic(8, 17))
	defer unsubscribeOtherTenant()

	want := Event{Name: "scan.progress", Data: []byte(`{"courseId":42,"stage":"scanning"}`)}
	if err := b.publish(context.Background(), topic(7, 17), want); err != nil {
		t.Fatalf("publish returned error: %v", err)
	}
	select {
	case got := <-first:
		if got.Name != want.Name || string(got.Data) != string(want.Data) {
			t.Fatalf("unexpected event: %+v", got)
		}
	default:
		t.Fatal("event was not delivered to the matching tenant")
	}
	select {
	case got := <-second:
		t.Fatalf("event crossed user boundary: %+v", got)
	default:
	}
	select {
	case got := <-otherTenant:
		t.Fatalf("event crossed tenant boundary: %+v", got)
	default:
	}
}

func TestBrokerPublishDoesNotBlockOnSlowSubscriber(t *testing.T) {
	b := newBroker()
	_, unsubscribe := b.subscribe(topic(7, 17))
	defer unsubscribe()
	for i := 0; i < 100; i++ {
		if err := b.publish(context.Background(), topic(7, 17), Event{Name: "progress"}); err != nil {
			t.Fatalf("publish returned error: %v", err)
		}
	}
}

func TestEventsRouteAuthenticatesAndStreamsTenantEvents(t *testing.T) {
	gin.SetMode(gin.TestMode)
	module := New(testAuthenticator{principal: sharedAuth.Principal{AgentID: 17, TenantID: 7}})
	router := gin.New()
	module.RegisterRoutes(router.Group("/"))
	server := httptest.NewServer(router)
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if err := module.Publish(context.Background(), 7, 17, Event{Name: "scan.progress", Data: []byte(`{"courseId":42,"stage":"scanning"}`)}); err != nil {
		t.Fatalf("publish returned error: %v", err)
	}
	lines := make(chan string, 16)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		scanner := bufio.NewScanner(response.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()
	var eventLine, dataLine string
	deadline := time.After(time.Second)
	for eventLine == "" || dataLine == "" {
		select {
		case line := <-lines:
			if line == "event: scan.progress" {
				eventLine = line
			}
			if line == `data: {"courseId":42,"stage":"scanning"}` {
				dataLine = line
			}
		case <-deadline:
			cancel()
			t.Fatal("timed out waiting for streamed event")
		}
	}
	cancel()
	<-readDone
	if response.StatusCode != http.StatusOK {
		t.Fatalf("unexpected SSE status %d", response.StatusCode)
	}
	if response.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("missing nginx streaming header: %v", response.Header)
	}
	if eventLine != "event: scan.progress" || dataLine != `data: {"courseId":42,"stage":"scanning"}` {
		t.Fatalf("event was not streamed: %q %q", eventLine, dataLine)
	}
}

func TestEventsRouteRejectsUnauthenticatedRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	module := New(testAuthenticator{status: http.StatusUnauthorized})
	router := gin.New()
	module.RegisterRoutes(router.Group("/"))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/events", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("unexpected status for unauthenticated events request: %d", response.Code)
	}
}
