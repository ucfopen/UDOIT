package realtime

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"rewritetest/internal/auth"
	"rewritetest/internal/shared/apperr"
	sharedAuth "rewritetest/internal/shared/auth"

	"github.com/gin-gonic/gin"
)

// Event is a named server-sent event published to a realtime topic.
type Event struct {
	Name string
	Data []byte
}

// Publisher publishes events without coupling application modules to SSE.
type Publisher interface {
	Publish(ctx context.Context, tenantID, userID int64, event Event) error
}

type Module struct {
	authenticator auth.Authenticator
	broker        *broker
}

func New(authenticator auth.Authenticator) *Module {
	b := newBroker()
	return &Module{authenticator: authenticator, broker: b}
}

func (m *Module) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("/events", m.authenticator.WithAuth(), m.handleEvents)
}

func (m *Module) handleEvents(c *gin.Context) {
	principal, ok := sharedAuth.GetPrincipal(c)
	if !ok {
		c.Error(apperr.Unauthorized())
		return
	}
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.Error(apperr.Internal("Failed to get flusher for SSE"))
		return
	}
	events, unsubscribe := m.broker.subscribe(topic(principal.TenantID, principal.AgentID))
	defer unsubscribe()
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	_, _ = c.Writer.Write([]byte(": connected\n\n"))
	flusher.Flush()

	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case event, open := <-events:
			if !open {
				return
			}
			if event.Name != "" && !strings.ContainsAny(event.Name, "\r\n") {
				_, _ = fmt.Fprintf(c.Writer, "event: %s\n", event.Name)
			}
			for _, line := range strings.Split(string(event.Data), "\n") {
				_, _ = fmt.Fprintf(c.Writer, "data: %s\n", strings.TrimSuffix(line, "\r"))
			}
			_, _ = c.Writer.Write([]byte("\n"))
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = c.Writer.Write([]byte(": heartbeat\n\n"))
			flusher.Flush()
		case <-c.Request.Context().Done():
			return
		}
	}
}

func (m *Module) Publish(ctx context.Context, tenantID, userID int64, event Event) error {
	return m.broker.publish(ctx, topic(tenantID, userID), event)
}

type topicKey struct {
	tenantID int64
	userID   int64
}

func topic(tenantID, userID int64) topicKey { return topicKey{tenantID: tenantID, userID: userID} }

type broker struct {
	mu          sync.RWMutex
	subscribers map[topicKey]map[chan Event]struct{}
}

func newBroker() *broker { return &broker{subscribers: make(map[topicKey]map[chan Event]struct{})} }

func (b *broker) publish(ctx context.Context, key topicKey, event Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for subscriber := range b.subscribers[key] {
		// A slow client must not hold up scan work or other subscribers, hence the default case.
		select {
		case subscriber <- event:
		default:
		}
	}
	return nil
}

func (b *broker) subscribe(key topicKey) (<-chan Event, func()) {
	ch := make(chan Event, 16)
	b.mu.Lock()
	if b.subscribers[key] == nil {
		b.subscribers[key] = make(map[chan Event]struct{})
	}
	b.subscribers[key][ch] = struct{}{}
	b.mu.Unlock()

	var once sync.Once
	return ch, func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.subscribers[key], ch)
			if len(b.subscribers[key]) == 0 {
				delete(b.subscribers, key)
			}
			close(ch)
			b.mu.Unlock()
		})
	}
}
