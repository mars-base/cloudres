package huawei

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/mars-base/cloudres/internal/core"
)

type ELBFetcher struct{}

func (f *ELBFetcher) ResourceType() string { return "elb" }

func (f *ELBFetcher) Fetch(ctx context.Context, p *core.Provider) ([]core.Resource, error) {
	return fetchByProfiles(ctx, p, fetchELBProfile)
}

type elbEIP struct {
	EipID      string `json:"eip_id"`
	EipAddress string `json:"eip_address"`
	IPVersion  int    `json:"ip_version"`
}

type elbLoadBalancer struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Type               string   `json:"type"`
	VipAddress         string   `json:"vip_address"`
	VipSubnetCidrID    string   `json:"vip_subnet_cidr_id"`
	VpcID              string   `json:"vpc_id"`
	ProvisioningStatus string   `json:"provisioning_status"`
	OperatingStatus    string   `json:"operating_status"`
	Description        string   `json:"description"`
	CreatedAt          string   `json:"created_at"`
	Eips               []elbEIP `json:"eips"`
}

// elbCertificate holds certificate metadata only. The list API also returns the
// PEM body and private key, which are deliberately not decoded so they can
// never reach the cache.
type elbCertificate struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Type            string   `json:"type"`
	Domain          string   `json:"domain"`
	CommonName      string   `json:"common_name"`
	ExpireTime      string   `json:"expire_time"`
	CreatedAt       string   `json:"created_at"`
	Fingerprint     string   `json:"fingerprint"`
	SubjectAltNames []string `json:"subject_alternative_names"`
}

type elbRule struct {
	Type        string `json:"type"`
	CompareType string `json:"compare_type"`
	Key         string `json:"key"`
	Value       string `json:"value"`
	Invert      bool   `json:"invert"`
}

type elbPolicy struct {
	ID             string    `json:"id"`
	Action         string    `json:"action"`
	RedirectPoolID string    `json:"redirect_pool_id"`
	RedirectURL    string    `json:"redirect_url"`
	Rules          []elbRule `json:"rules,omitempty"`
}

type elbListener struct {
	ID                     string           `json:"id"`
	Name                   string           `json:"name"`
	Protocol               string           `json:"protocol"`
	ProtocolPort           int              `json:"protocol_port"`
	DefaultPoolID          string           `json:"default_pool_id"`
	DefaultTLSContainerRef string           `json:"default_tls_container_ref"`
	SNIContainerRefs       []string         `json:"sni_container_refs"`
	AdminStateUp           bool             `json:"admin_state_up"`
	Description            string           `json:"description"`
	Policies               []elbPolicy      `json:"policies,omitempty"`
	Certificates           []elbCertificate `json:"certificates,omitempty"`
}

// elbEnriched is stored in RawJSON: the load balancer plus its listeners,
// forwarding rules and certificate metadata, so the detail view can show which
// domains an LB serves without another API round-trip.
type elbEnriched struct {
	elbLoadBalancer
	Listeners []elbListener `json:"listeners,omitempty"`
}

const elbPageSize = 200

// elbListAll pages a marker-based ELB list call and returns the entries of the
// named top-level array. The marker is the ID of the last record of the
// previous page; requests stop once a short page comes back.
func elbListAll(ctx context.Context, profile, region, operation, arrayKey string, extraArgs []string) ([]json.RawMessage, error) {
	var all []json.RawMessage
	marker := ""

	for {
		args := []string{"ELB", operation, "--cli-output=json",
			"--limit=" + strconv.Itoa(elbPageSize),
		}
		args = append(args, extraArgs...)
		if region != "" {
			args = append(args, "--cli-region="+region)
		}
		if marker != "" {
			args = append(args, "--marker="+marker)
		}

		out, err := runHuawei(ctx, args, profile)
		if err != nil {
			return nil, err
		}

		var page map[string]json.RawMessage
		if err := json.Unmarshal(out, &page); err != nil {
			return nil, fmt.Errorf("parse %s response: %w", operation, err)
		}

		var items []json.RawMessage
		if raw, ok := page[arrayKey]; ok {
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, fmt.Errorf("parse %s items: %w", operation, err)
			}
		}

		all = append(all, items...)

		if len(items) < elbPageSize {
			break
		}

		var last struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(items[len(items)-1], &last); err != nil || last.ID == "" || last.ID == marker {
			break
		}
		marker = last.ID
	}

	return all, nil
}

// elbCertificates returns every certificate of the region keyed by ID, so
// listeners can resolve their TLS references from a single listing.
func elbCertificates(ctx context.Context, profile, region string) (map[string]elbCertificate, error) {
	raw, err := elbListAll(ctx, profile, region, "ListCertificates", "certificates", nil)
	if err != nil {
		return nil, err
	}

	certs := make(map[string]elbCertificate, len(raw))
	for _, r := range raw {
		var c elbCertificate
		if err := json.Unmarshal(r, &c); err != nil {
			return nil, fmt.Errorf("parse elb certificate: %w", err)
		}
		if c.ID != "" {
			certs[c.ID] = c
		}
	}

	return certs, nil
}

func elbListeners(ctx context.Context, profile, region, lbID string, certs map[string]elbCertificate) ([]elbListener, error) {
	raw, err := elbListAll(ctx, profile, region, "ListListeners", "listeners",
		[]string{"--loadbalancer_id.1=" + lbID})
	if err != nil {
		return nil, err
	}

	listeners := make([]elbListener, 0, len(raw))
	for _, r := range raw {
		var l elbListener
		if err := json.Unmarshal(r, &l); err != nil {
			return nil, fmt.Errorf("parse elb listener: %w", err)
		}

		policies, err := elbPolicies(ctx, profile, region, l.ID)
		if err != nil {
			return nil, err
		}
		l.Policies = policies
		l.Certificates = elbListenerCerts(l, certs)
		listeners = append(listeners, l)
	}

	return listeners, nil
}

// elbListenerCerts resolves the listener's default and SNI TLS references,
// preserving order and skipping references that no longer resolve.
func elbListenerCerts(l elbListener, certs map[string]elbCertificate) []elbCertificate {
	refs := make([]string, 0, len(l.SNIContainerRefs)+1)
	if l.DefaultTLSContainerRef != "" {
		refs = append(refs, l.DefaultTLSContainerRef)
	}
	refs = append(refs, l.SNIContainerRefs...)

	seen := make(map[string]bool, len(refs))
	out := make([]elbCertificate, 0, len(refs))
	for _, ref := range refs {
		if seen[ref] {
			continue
		}
		seen[ref] = true
		if c, ok := certs[ref]; ok {
			out = append(out, c)
		}
	}

	if len(out) == 0 {
		return nil
	}
	return out
}

func elbPolicies(ctx context.Context, profile, region, listenerID string) ([]elbPolicy, error) {
	raw, err := elbListAll(ctx, profile, region, "ListL7Policies", "l7policies",
		[]string{"--listener_id.1=" + listenerID})
	if err != nil {
		return nil, err
	}

	policies := make([]elbPolicy, 0, len(raw))
	for _, r := range raw {
		var p elbPolicy
		if err := json.Unmarshal(r, &p); err != nil {
			return nil, fmt.Errorf("parse elb l7policy: %w", err)
		}

		rules, err := elbRules(ctx, profile, region, p.ID)
		if err != nil {
			return nil, err
		}
		p.Rules = rules
		policies = append(policies, p)
	}

	return policies, nil
}

func elbRules(ctx context.Context, profile, region, policyID string) ([]elbRule, error) {
	raw, err := elbListAll(ctx, profile, region, "ListL7Rules", "rules",
		[]string{"--l7policy_id=" + policyID})
	if err != nil {
		return nil, err
	}

	rules := make([]elbRule, 0, len(raw))
	for _, r := range raw {
		var rule elbRule
		if err := json.Unmarshal(r, &rule); err != nil {
			return nil, fmt.Errorf("parse elb l7rule: %w", err)
		}
		rules = append(rules, rule)
	}

	return rules, nil
}

func fetchELBProfile(ctx context.Context, profile, region string) ([]core.Resource, error) {
	raw, err := elbListAll(ctx, profile, region, "ListLoadbalancers", "loadbalancers", nil)
	if err != nil {
		return nil, err
	}

	if len(raw) == 0 {
		return nil, nil
	}

	certs, err := elbCertificates(ctx, profile, region)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	allResources := make([]core.Resource, 0, len(raw))

	for _, r := range raw {
		var lb elbLoadBalancer
		if err := json.Unmarshal(r, &lb); err != nil {
			return nil, fmt.Errorf("parse elb loadbalancer: %w", err)
		}

		listeners, err := elbListeners(ctx, profile, region, lb.ID, certs)
		if err != nil {
			return nil, err
		}

		enriched := elbEnriched{elbLoadBalancer: lb, Listeners: listeners}
		rawJSON, err := json.Marshal(enriched)
		if err != nil {
			return nil, fmt.Errorf("marshal elb %s: %w", lb.ID, err)
		}

		status := lb.OperatingStatus
		if status == "" {
			status = lb.ProvisioningStatus
		}

		allResources = append(allResources, core.Resource{
			Provider:     "huawei",
			ResourceType: "elb",
			Region:       region,
			ResourceID:   lb.ID,
			ResourceName: lb.Name,
			Status:       status,
			RawJSON:      string(rawJSON),
			SyncedAt:     now,
		})
	}

	return allResources, nil
}
