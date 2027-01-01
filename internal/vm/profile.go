package vm

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
)

const (
	Simulated = "simulated"
	AWS       = "aws"
)

// Profile is operator input. The API snapshots it at admission. Recovery reads
// the stored copy even after the operator has selected a different default.
type Profile struct {
	Version      int    `json:"version"`
	Region       string `json:"region"`
	InstanceType string `json:"instance_type"`
	CPUCores     int32  `json:"cpu_cores"`
	MemoryMB     int32  `json:"memory_mb"`
	ImagePattern string `json:"image_pattern"`
	Architecture string `json:"architecture"`
	VolumeType   string `json:"volume_type"`
	VolumeGiB    int32  `json:"volume_gib"`
}

func LoadProfile() (Profile, error) {
	path := os.Getenv("PROVISIONING_CONFIG")
	if path == "" {
		path = "config/provisioning.json"
	}
	f, err := os.Open(path)
	if err != nil {
		return Profile{}, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	var p Profile
	if dec.Decode(&p) != nil || dec.Decode(new(any)) != io.EOF || !p.Safe() {
		return Profile{}, errors.New("invalid or unsafe provisioning configuration")
	}
	return p, nil
}

// These limits apply even to operator configuration. The AWS adapter also
// verifies actual type metadata and Free Tier eligibility before spending.
func (p Profile) Safe() bool {
	return p.Version > 0 && p.Region == EC2Region && strings.HasPrefix(p.InstanceType, "t3.") &&
		p.CPUCores > 0 && p.CPUCores <= 2 && p.MemoryMB >= 512 && p.MemoryMB <= 2048 && p.MemoryMB%512 == 0 &&
		strings.HasPrefix(p.ImagePattern, "al2023-ami-2023.") && strings.HasSuffix(p.ImagePattern, "-x86_64") &&
		p.Architecture == "x86_64" && p.VolumeType == "gp3" && p.VolumeGiB > 0 && p.VolumeGiB <= 8
}
