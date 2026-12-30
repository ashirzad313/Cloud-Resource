package vm

import "time"

// Event records a committed state change, not a rejected request.
type Event struct {
	ID         int64     `json:"id"`
	VMID       string    `json:"vm_id"`
	FromStatus string    `json:"from_status"`
	ToStatus   string    `json:"to_status"`
	CreatedAt  time.Time `json:"created_at"`
	Source     *string   `json:"source,omitempty"`
}
