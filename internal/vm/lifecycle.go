package vm

// Lifecycle states match the CHECK constraint in PostgreSQL.
const (
	StatusProvisioning = "provisioning"
	StatusStopped      = "stopped"
	StatusStarting     = "starting"
	StatusRunning      = "running"
	StatusStopping     = "stopping"
	StatusTerminating  = "terminating"
	StatusTerminated   = "terminated"
	StatusError        = "error"
)
