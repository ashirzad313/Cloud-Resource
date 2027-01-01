package vm

import "time"

// VirtualMachine represents a VM resource independent of the database driver.
type VirtualMachine struct {
	ID        string    `json:"id"`
	OwnerID   string    `json:"owner_id"`
	Name      string    `json:"name"`
	CPUCores  int32     `json:"cpu_cores"`
	MemoryMB  int32     `json:"memory_mb"`
	Region    string    `json:"region"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Provider             string     `json:"provider"`
	ManagementMode       string     `json:"management_mode"`
	ConfigurationVersion int        `json:"configuration_version,omitempty"`
	ProvisioningIssue    *string    `json:"provisioning_issue,omitempty"`
	ExpiresAt            *time.Time `json:"expires_at,omitempty"`
	CleanupPending       bool       `json:"cleanup_pending,omitempty"`
	EC2Managed           bool       `json:"ec2_managed,omitempty"`
	EC2InstanceID        *string    `json:"ec2_instance_id,omitempty"`
	EC2State             *string    `json:"ec2_state,omitempty"`
	EC2ObservedAt        *time.Time `json:"ec2_observed_at,omitempty"`
	EC2ControlUntil      *time.Time `json:"ec2_control_until,omitempty"`
	EC2Target            *string    `json:"ec2_target,omitempty"`
	EC2Issue             *string    `json:"ec2_issue,omitempty"`
}
