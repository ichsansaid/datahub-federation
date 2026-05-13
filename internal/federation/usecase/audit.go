package usecase

import (
	"context"
	"sync"
	"time"
)

// AuditEntry represents a single audit log entry.
// It records metadata about a tenant request but does NOT include the response data payload.
type AuditEntry struct {
	TenantID   string
	ViewName   string
	Entities   []string
	Timestamp  time.Time
	Status     int
	DurationMs int64
}

// AuditStorage defines the interface for persisting audit entries.
type AuditStorage interface {
	WriteEntry(ctx context.Context, entry *AuditEntry) error
}

// AuditLogger provides async audit logging via a buffered channel.
// It buffers entries in memory if storage is unavailable and retries on recovery.
type AuditLogger struct {
	buffer    chan *AuditEntry
	storage   AuditStorage
	maxBuffer int

	// overflow stores entries that couldn't be sent to the channel (when buffer is full)
	overflow   []*AuditEntry
	overflowMu sync.Mutex

	done chan struct{}
	wg   sync.WaitGroup
}

// NewAuditLogger creates a new AuditLogger with the given storage backend and buffer size.
// If bufferSize is <= 0, it defaults to 1000.
func NewAuditLogger(storage AuditStorage, bufferSize int) *AuditLogger {
	if bufferSize <= 0 {
		bufferSize = 1000
	}

	return &AuditLogger{
		buffer:    make(chan *AuditEntry, bufferSize),
		storage:   storage,
		maxBuffer: bufferSize,
		overflow:  make([]*AuditEntry, 0),
		done:      make(chan struct{}),
	}
}

// Log enqueues an audit entry for async writing.
// If the buffer channel is full, the entry is stored in an overflow buffer.
// This method never blocks the caller.
func (al *AuditLogger) Log(entry *AuditEntry) {
	if entry == nil {
		return
	}

	select {
	case al.buffer <- entry:
		// Successfully enqueued
	default:
		// Channel full — store in overflow buffer
		al.overflowMu.Lock()
		if len(al.overflow) < al.maxBuffer {
			al.overflow = append(al.overflow, entry)
		}
		al.overflowMu.Unlock()
	}
}

// Start begins the background goroutine that drains the buffer and writes entries to storage.
// It retries overflow entries when storage becomes available.
func (al *AuditLogger) Start(ctx context.Context) {
	al.wg.Add(1)
	go al.processLoop(ctx)
}

// Stop gracefully shuts down the audit logger, draining remaining entries.
func (al *AuditLogger) Stop() {
	close(al.done)
	al.wg.Wait()
}

// processLoop is the background goroutine that processes audit entries.
func (al *AuditLogger) processLoop(ctx context.Context) {
	defer al.wg.Done()

	retryTicker := time.NewTicker(5 * time.Second)
	defer retryTicker.Stop()

	for {
		select {
		case <-al.done:
			// Drain remaining entries on shutdown
			al.drain(ctx)
			return
		case <-ctx.Done():
			al.drain(ctx)
			return
		case entry := <-al.buffer:
			al.writeEntry(ctx, entry)
		case <-retryTicker.C:
			al.retryOverflow(ctx)
		}
	}
}

// writeEntry attempts to write a single entry to storage.
// If storage fails, the entry is moved to the overflow buffer for retry.
func (al *AuditLogger) writeEntry(ctx context.Context, entry *AuditEntry) {
	if al.storage == nil {
		al.overflowMu.Lock()
		if len(al.overflow) < al.maxBuffer {
			al.overflow = append(al.overflow, entry)
		}
		al.overflowMu.Unlock()
		return
	}

	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := al.storage.WriteEntry(writeCtx, entry); err != nil {
		// Storage unavailable — buffer for retry
		al.overflowMu.Lock()
		if len(al.overflow) < al.maxBuffer {
			al.overflow = append(al.overflow, entry)
		}
		al.overflowMu.Unlock()
	}
}

// retryOverflow attempts to write buffered overflow entries to storage.
func (al *AuditLogger) retryOverflow(ctx context.Context) {
	al.overflowMu.Lock()
	if len(al.overflow) == 0 {
		al.overflowMu.Unlock()
		return
	}

	// Take all overflow entries
	entries := al.overflow
	al.overflow = make([]*AuditEntry, 0)
	al.overflowMu.Unlock()

	// Try to write each entry
	var failed []*AuditEntry
	for _, entry := range entries {
		writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if err := al.storage.WriteEntry(writeCtx, entry); err != nil {
			failed = append(failed, entry)
		}
		cancel()
	}

	// Put failed entries back in overflow
	if len(failed) > 0 {
		al.overflowMu.Lock()
		al.overflow = append(al.overflow, failed...)
		// Cap overflow at maxBuffer
		if len(al.overflow) > al.maxBuffer {
			al.overflow = al.overflow[:al.maxBuffer]
		}
		al.overflowMu.Unlock()
	}
}

// drain processes all remaining entries in the buffer channel.
func (al *AuditLogger) drain(ctx context.Context) {
	for {
		select {
		case entry := <-al.buffer:
			al.writeEntry(ctx, entry)
		default:
			return
		}
	}
}

// BufferedCount returns the number of entries currently in the overflow buffer.
// This is useful for monitoring and testing.
func (al *AuditLogger) BufferedCount() int {
	al.overflowMu.Lock()
	defer al.overflowMu.Unlock()
	return len(al.overflow)
}

// PendingCount returns the number of entries in the channel buffer.
// This is useful for monitoring and testing.
func (al *AuditLogger) PendingCount() int {
	return len(al.buffer)
}
