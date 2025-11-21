package workers

import (
	"log"
	"time"

	"linkup/internal/services"
)

// PingWorker handles ping-related background tasks
type PingWorker struct {
	pingService *services.PingService
	ticker      *time.Ticker
	done        chan bool
}

// NewPingWorker creates a new ping worker
func NewPingWorker(pingSvc *services.PingService) *PingWorker {
	return &PingWorker{
		pingService: pingSvc,
		done:        make(chan bool),
	}
}

// Start begins the worker loop that runs every 5 minutes
func (w *PingWorker) Start() {
	log.Println("Ping worker started")

	// Create ticker that fires every 5 minutes
	w.ticker = time.NewTicker(5 * time.Minute)

	// Run immediately on startup
	go w.runPingTasks()

	// Run on ticker
	go func() {
		for {
			select {
			case <-w.ticker.C:
				w.runPingTasks()
			case <-w.done:
				log.Println("Ping worker stopped")
				return
			}
		}
	}()
}

// Stop gracefully stops the worker
func (w *PingWorker) Stop() {
	if w.ticker != nil {
		w.ticker.Stop()
	}
	w.done <- true
}

// runPingTasks performs all ping-related background tasks
func (w *PingWorker) runPingTasks() {
	log.Println("Running ping background tasks...")

	// Process re-pings (30 minutes after creation)
	rePingCount, err := w.pingService.ProcessRePings()
	if err != nil {
		log.Printf("Error processing re-pings: %v", err)
	} else if rePingCount > 0 {
		log.Printf("Sent %d re-ping reminders", rePingCount)
	}

	// Expire old pings (60 minutes after creation)
	expiredCount, err := w.pingService.ProcessExpirations()
	if err != nil {
		log.Printf("Error processing expirations: %v", err)
	} else if expiredCount > 0 {
		log.Printf("Expired %d pings", expiredCount)
	}

	if rePingCount == 0 && expiredCount == 0 {
		log.Println("No pings needed processing")
	}
}

// RunNow triggers an immediate run (useful for testing)
func (w *PingWorker) RunNow() {
	w.runPingTasks()
}
