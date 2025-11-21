package workers

import (
	"log"
	"time"

	"linkup/internal/services"
)

// LinkUpWorker handles Link Up status auto-clear
type LinkUpWorker struct {
	pingService *services.PingService
	ticker      *time.Ticker
	done        chan bool
}

// NewLinkUpWorker creates a new Link Up worker
func NewLinkUpWorker(pingSvc *services.PingService) *LinkUpWorker {
	return &LinkUpWorker{
		pingService: pingSvc,
		done:        make(chan bool),
	}
}

// Start begins the worker loop that runs every minute
func (w *LinkUpWorker) Start() {
	log.Println("Link Up auto-clear worker started")

	// Create ticker that fires every minute
	w.ticker = time.NewTicker(1 * time.Minute)

	// Run immediately on startup
	go w.runLinkUpClear()

	// Run on ticker
	go func() {
		for {
			select {
			case <-w.ticker.C:
				w.runLinkUpClear()
			case <-w.done:
				log.Println("Link Up worker stopped")
				return
			}
		}
	}()
}

// Stop gracefully stops the worker
func (w *LinkUpWorker) Stop() {
	if w.ticker != nil {
		w.ticker.Stop()
	}
	w.done <- true
}

// runLinkUpClear clears expired Link Up statuses
func (w *LinkUpWorker) runLinkUpClear() {
	clearedCount, err := w.pingService.ClearExpiredLinkUps()
	if err != nil {
		log.Printf("Error clearing Link Ups: %v", err)
	} else if clearedCount > 0 {
		log.Printf("Auto-cleared %d Link Up statuses (>15 min)", clearedCount)
	}
}

// RunNow triggers an immediate run (useful for testing)
func (w *LinkUpWorker) RunNow() {
	w.runLinkUpClear()
}
