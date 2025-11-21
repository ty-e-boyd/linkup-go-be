package workers

import (
	"log"
	"time"

	"linkup/internal/services"
)

// StatusResetWorker handles automatic status resets
type StatusResetWorker struct {
	statusService *services.StatusService
	ticker        *time.Ticker
	done          chan bool
}

// NewStatusResetWorker creates a new status reset worker
func NewStatusResetWorker(statusSvc *services.StatusService) *StatusResetWorker {
	return &StatusResetWorker{
		statusService: statusSvc,
		done:          make(chan bool),
	}
}

// Start begins the worker loop that runs every hour
func (w *StatusResetWorker) Start() {
	log.Println("Status reset worker started")

	// Create ticker that fires every hour
	w.ticker = time.NewTicker(1 * time.Hour)

	// Run immediately on startup
	go w.runStatusResets()

	// Run on ticker
	go func() {
		for {
			select {
			case <-w.ticker.C:
				w.runStatusResets()
			case <-w.done:
				log.Println("Status reset worker stopped")
				return
			}
		}
	}()
}

// Stop gracefully stops the worker
func (w *StatusResetWorker) Stop() {
	if w.ticker != nil {
		w.ticker.Stop()
	}
	w.done <- true
}

// runStatusResets performs all status reset operations
func (w *StatusResetWorker) runStatusResets() {
	log.Println("Running status reset checks...")

	// Reset expired statuses (status_until in the past)
	expiredCount, err := w.statusService.ResetExpiredStatuses()
	if err != nil {
		log.Printf("Error resetting expired statuses: %v", err)
	} else if expiredCount > 0 {
		log.Printf("Reset %d expired statuses", expiredCount)
	}

	// Reset statuses for users past midnight
	// Note: This uses a simplified UTC-based reset
	// In production, you'd want to:
	// 1. Store user timezone preference in User model
	// 2. Calculate midnight in each user's timezone
	// 3. Reset statuses accordingly
	midnightCount, err := w.statusService.ResetMidnightStatuses()
	if err != nil {
		log.Printf("Error resetting midnight statuses: %v", err)
	} else if midnightCount > 0 {
		log.Printf("Reset %d statuses at midnight", midnightCount)
	}

	if expiredCount == 0 && midnightCount == 0 {
		log.Println("No statuses needed resetting")
	}
}

// RunNow triggers an immediate status reset check (useful for testing)
func (w *StatusResetWorker) RunNow() {
	w.runStatusResets()
}
