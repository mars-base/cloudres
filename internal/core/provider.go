// Package core defines the shared types and interfaces used across CLI and TUI layers.
package core

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"
)

// Provider represents a detected cloud provider with CLI access.
type Provider struct {
	Name           string              `json:"name"`
	CLIPath        string              `json:"cli_path"`
	ConfigPath     string              `json:"config_path"`
	ConfigExplicit bool                `json:"-"` // config file came from the --config flag
	Profiles       []string            `json:"profiles"`
	Regions        []string            `json:"regions"`
	ProfileRegions map[string][]string `json:"profile_regions"` // profile name → regions
	ActiveProfile  string              `json:"active_profile"`  // TUI 选中的 profile，CLI 调用时传 --profile
	DetectedAt     time.Time           `json:"detected_at"`
}

// CacheProfile returns the profile key used to partition cached resources.
// When a vendor config file is explicitly supplied via --config, a short hash
// of the file path is appended so that same-named profiles from different
// config files (e.g. two accounts both using "default") never share rows.
func (p *Provider) CacheProfile() string {
	if !p.ConfigExplicit || p.ConfigPath == "" {
		return p.ActiveProfile
	}
	sum := sha256.Sum256([]byte(p.ConfigPath))
	return p.ActiveProfile + "@" + fmt.Sprintf("%x", sum[:4])
}

// Resource represents a single cloud resource cached in SQLite.
type Resource struct {
	Provider     string    `json:"provider"`
	Profile      string    `json:"profile"`
	ResourceType string    `json:"resource_type"`
	Region       string    `json:"region"`
	ResourceID   string    `json:"resource_id"`
	ResourceName string    `json:"resource_name"`
	Status       string    `json:"status"`
	RawJSON      string    `json:"raw_json"`
	SyncedAt     time.Time `json:"synced_at"`
}

// Columns returns the compact display column headers for a resource type (table view).
func Columns(provider, resourceType string) []string {
	switch {
	case provider == "huawei" && resourceType == "ecs":
		return []string{"ID", "Name", "Status", "Flavor", "IP", "ChargeMode"}
	case provider == "huawei" && resourceType == "vpc":
		return []string{"ID", "Name", "CIDR", "Status"}
	case provider == "huawei" && resourceType == "subnet":
		return []string{"ID", "Name", "CIDR", "VPC", "Status"}
	case provider == "huawei" && resourceType == "rds":
		return []string{"ID", "Name", "Status", "Engine", "Type", "Flavor"}
	case provider == "huawei" && resourceType == "dcs":
		return []string{"ID", "Name", "Status", "Engine", "Capacity", "IP"}
	case provider == "huawei" && resourceType == "evs":
		return []string{"ID", "Name", "Status", "Size(GB)", "Type", "Attached"}
	case provider == "huawei" && resourceType == "eip":
		return []string{"IP", "Status", "Type", "Bandwidth", "Instance"}
	case provider == "huawei" && resourceType == "elb":
		return []string{"ID", "Name", "Status", "VIP", "EIP", "Listeners", "Domains"}
	}
	switch resourceType {
	case "ecs":
		return []string{"ID", "Name", "Status", "Type", "IP", "AutoRenew"}
	case "vpc":
		return []string{"ID", "Name", "CIDR", "Status"}
	case "vsw":
		return []string{"ID", "Name", "CIDR", "Zone", "Status"}
	case "rds":
		return []string{"ID", "Name", "Status", "Engine", "Usage"}
	case "tair":
		return []string{"ID", "Name", "Status", "Type", "Edition", "Version", "Memory"}
	case "pdb":
		return []string{"ID", "Name", "Status", "Engine", "Usage"}
	case "oss":
		return []string{"Bucket", "Region", "Class"}
	case "slb":
		return []string{"ID", "Name", "Status", "AddressType", "Address"}
	case "alb":
		return []string{"ID", "Name", "Status", "Edition", "DNS"}
	case "nlb":
		return []string{"ID", "Name", "Status", "Type", "DNS"}
	case "ess":
		return []string{"ID", "Name", "Status", "Active/Max", "GroupType"}
	case "ram":
		return []string{"ID", "Name", "DisplayName", "Created"}
	case "cms-ct":
		return []string{"ID", "Name", "Mail", "SMS", "Groups"}
	case "cms-cg":
		return []string{"Name", "Contacts", "Created"}
	case "cms-alert":
		return []string{"Name", "State", "Enabled", "Namespace", "Metric", "Threshold", "Groups"}
	case "arms-ct":
		return []string{"ID", "Name", "Email", "Phone", "EmailStatus", "PhoneStatus"}
	case "arms-cg":
		return []string{"ID", "Name", "Status", "Contacts", "Members"}
	case "arms-alert":
		return []string{"Name", "Status", "Region", "Level", "Type", "Ways", "Created"}
	case "cas":
		return []string{"ID", "Name", "Domain", "Status", "Issuer", "Expire"}
	case "ack":
		return []string{"ID", "Name", "State", "Version", "Type", "Region", "Nodes", "Created"}
	case "acr":
		return []string{"ID", "Name", "Status", "Spec", "Region", "NS", "Repos", "ACL", "Created"}
	case "acl":
		return []string{"ID", "Name", "Status", "IPs", "ALBs", "Listeners", "Created"}
	case "kfk":
		return []string{"ID", "Name", "Status", "Series", "Topics", "Groups", "SASL", "ACLs", "Region", "Created"}
	case "ck":
		return []string{"ID", "Name", "Status", "Edition", "Version", "Arch", "Nodes", "Storage", "Disk", "Region"}
	case "prom":
		return []string{"ID", "Name", "Status", "Type", "Pay", "Grafana", "Region", "Created"}
	default:
		return []string{"ID", "Name", "Status", "Region"}
	}
}

// Detail returns key-value pairs for the detail view of a resource.
func (r Resource) Detail() [][2]string {
	if r.Provider == "huawei" {
		return r.huaweiDetail()
	}
	switch r.ResourceType {
	case "ecs":
		return r.ecsDetail()
	case "vpc":
		return r.vpcDetail()
	case "vsw":
		return r.vswDetail()
	case "rds":
		return r.rdsDetail()
	case "tair":
		return r.tairDetail()
	case "pdb":
		return r.polarDBDetail()
	case "oss":
		return r.ossDetail()
	case "slb":
		return r.slbDetail()
	case "alb":
		return r.albDetail()
	case "nlb":
		return r.nlbDetail()
	case "ess":
		return r.essDetail()
	case "ram":
		return r.ramDetail()
	case "cms-ct":
		return r.cmsContactDetail()
	case "cms-cg":
		return r.cmsCGDetail()
	case "cms-alert":
		return r.cmsAlertDetail()
	case "arms-ct":
		return r.armsContactDetail()
	case "arms-cg":
		return r.armsContactGroupDetail()
	case "arms-alert":
		return r.armsAlertDetail()
	case "cas":
		return r.casDetail()
	case "ack":
		return r.ackDetail()
	case "acr":
		return r.acrDetail()
	case "acl":
		return r.aclDetail()
	case "kfk":
		return r.kafkaDetail()
	case "ck":
		return r.ckDetail()
	case "prom":
		return r.promDetail()
	default:
		return [][2]string{
			{"ID", r.ResourceID},
			{"Name", r.ResourceName},
			{"Status", r.Status},
			{"Region", r.Region},
		}
	}
}

// DetailFixed returns key-value pairs that should stay pinned (always
// visible, never scrolled away) at the top of the detail view, above the
// scrollable Detail() content. Most resources have none; Kafka pins its
// identity + config parameters here so long Config blocks stay readable.
func (r Resource) DetailFixed() [][2]string {
	if r.Provider == "huawei" {
		return nil
	}
	switch r.ResourceType {
	case "kfk":
		return r.kafkaDetailFixed()
	default:
		return nil
	}
}

// Row extracts display columns from a Resource as strings.
func (r Resource) Row() []string {
	if r.Provider == "huawei" {
		return r.huaweiRow()
	}
	switch r.ResourceType {
	case "ecs":
		return r.ecsRow()
	case "vpc":
		return r.vpcRow()
	case "vsw":
		return r.vswRow()
	case "rds":
		return r.rdsRow()
	case "tair":
		return r.tairRow()
	case "pdb":
		return r.polarDBRow()
	case "oss":
		return r.ossRow()
	case "slb":
		return r.slbRow()
	case "alb":
		return r.albRow()
	case "nlb":
		return r.nlbRow()
	case "ess":
		return r.essRow()
	case "ram":
		return r.ramRow()
	case "cms-ct":
		return r.cmsContactRow()
	case "cms-cg":
		return r.cmsCGRow()
	case "cms-alert":
		return r.cmsAlertRow()
	case "arms-ct":
		return r.armsContactRow()
	case "arms-cg":
		return r.armsContactGroupRow()
	case "arms-alert":
		return r.armsAlertRow()
	case "cas":
		return r.casRow()
	case "ack":
		return r.ackRow()
	case "acr":
		return r.acrRow()
	case "acl":
		return r.aclRow()
	case "kfk":
		return r.kafkaRow()
	case "ck":
		return r.ckRow()
	case "prom":
		return r.promRow()
	default:
		return []string{r.ResourceID, r.ResourceName, r.Status, r.Region}
	}
}

// ProviderDetector can scan for and detect a cloud provider.
type ProviderDetector interface {
	Name() string
	Detect(ctx context.Context) (*Provider, error)
	ResourceTypes() []string
	Fetchers() []ResourceFetcher
}

// RegionOption is one entry in a provider's static region catalog.
type RegionOption struct {
	ID   string
	Name string // localized display name, may be empty
}

// RegionSupport is optionally implemented by a ProviderDetector whose
// resource queries need an explicit region. Providers that do not implement
// it (currently Huawei) keep their existing behavior.
type RegionSupport interface {
	// RegionOptions returns the provider's static region catalog.
	RegionOptions() []RegionOption
	// RequiresRegion reports whether the resource type is queried per region.
	RequiresRegion(resourceType string) bool
	// SetRegion pins the endpoint region for subsequent CLI calls; an empty
	// value falls back to the provider's built-in default region.
	SetRegion(region string)
}

// ResourceFetcher fetches resources of a specific type from a provider.
type ResourceFetcher interface {
	ResourceType() string
	Fetch(ctx context.Context, p *Provider) ([]Resource, error)
}

// SyncLog records a sync operation.
type SyncLog struct {
	ID            int64
	Provider      string
	ResourceType  string
	Region        string
	StartedAt     time.Time
	CompletedAt   *time.Time
	Status        string
	Error         string
	ResourceCount int
}

// ProviderError represents a cloud CLI execution failure.
type ProviderError struct {
	Provider  string
	Operation string
	Stderr    string
	ExitCode  int
}

func (e *ProviderError) Error() string {
	return e.Provider + " " + e.Operation + " failed (exit " + itoa(e.ExitCode) + "): " + e.Stderr
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	s := ""
	neg := false
	if i < 0 {
		neg = true
		i = -i
	}
	for i > 0 {
		s = string(rune('0'+i%10)) + s
		i /= 10
	}
	if neg {
		s = "-" + s
	}
	return s
}
