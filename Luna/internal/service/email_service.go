package service

import (
	"fmt"
	"log/slog"
	"math/rand"
	"time"

	"github.com/sony/gobreaker"
)

// EmailService is the contract for sending transactional emails.
type EmailService interface {
	SendInvite(to, teamName string) error
}

// ── Mock ──────────────────────────────────────────────────────────────────────

// MockEmailService is a fake SMTP sender that randomly fails ~30 % of the time.
// Useful for triggering circuit-breaker behaviour in development / tests.
type MockEmailService struct{}

func NewMockEmailService() EmailService { return &MockEmailService{} }

func (m *MockEmailService) SendInvite(to, teamName string) error {
	// Simulate network latency
	time.Sleep(time.Duration(10+rand.Intn(40)) * time.Millisecond)

	if rand.Float64() < 0.30 {
		return fmt.Errorf("mock smtp: temporary delivery failure to %q", to)
	}

	slog.Info("mock email: invite sent", "to", to, "team", teamName)
	return nil
}

// ── Circuit Breaker wrapper ───────────────────────────────────────────────────

// CircuitBreakerEmailService wraps an EmailService with a gobreaker circuit
// breaker. Settings:
//   - Trips after 5 consecutive failures  (closed → open)
//   - Waits 30 s before probing again     (open → half-open)
//   - Requires 1 successful probe to recover (half-open → closed)
type CircuitBreakerEmailService struct {
	inner EmailService
	cb    *gobreaker.CircuitBreaker
}

func NewCircuitBreakerEmailService(inner EmailService) EmailService {
	settings := gobreaker.Settings{
		Name:        "email-service",
		MaxRequests: 1,            // probes allowed while half-open
		Interval:    time.Minute, // rolling window for counting failures in closed state
		Timeout:     30 * time.Second,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			return counts.ConsecutiveFailures >= 5
		},
		OnStateChange: func(name string, from, to gobreaker.State) {
			slog.Warn("circuit breaker state changed",
				"service", name,
				"from", from.String(),
				"to", to.String(),
			)
		},
	}

	return &CircuitBreakerEmailService{
		inner: inner,
		cb:    gobreaker.NewCircuitBreaker(settings),
	}
}

func (c *CircuitBreakerEmailService) SendInvite(to, teamName string) error {
	_, err := c.cb.Execute(func() (any, error) {
		return nil, c.inner.SendInvite(to, teamName)
	})
	if err != nil {
		return fmt.Errorf("email circuit breaker (%s): %w", c.cb.State().String(), err)
	}
	return nil
}
