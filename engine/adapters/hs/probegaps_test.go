package hs

import (
	"net/netip"
	"reflect"
	"testing"

	"tailscale.com/tailcfg"

	"github.com/frozenprocess/tailground/engine/eval"
)

// gapRule builds one packet-filter rule granting (proto number, port range) to
// one destination prefix.
func gapRule(proto []int, ip string, first, last uint16) tailcfg.FilterRule {
	return tailcfg.FilterRule{
		SrcIPs:  []string{"*"},
		IPProto: proto,
		DstPorts: []tailcfg.NetPortRange{{
			IP:    ip,
			Ports: tailcfg.PortRange{First: first, Last: last},
		}},
	}
}

// capRule builds one capability-only rule: an app grant with no ports.
func capRule() tailcfg.FilterRule {
	return tailcfg.FilterRule{
		SrcIPs: []string{"*"},
		CapGrant: []tailcfg.CapGrant{{
			Dsts: []netip.Prefix{netip.MustParsePrefix("100.64.0.2/32")},
			Caps: []tailcfg.PeerCapability{"example.com/cap"},
		}},
	}
}

var gapProbes = []eval.Probe{
	{Name: "https", Proto: "tcp", Port: 443},
	{Name: "dns", Proto: "udp", Port: 53},
	{Name: "icmp", Proto: "icmp"},
}

func TestProbeGaps(t *testing.T) {
	tests := []struct {
		name   string
		rules  map[uint64][]tailcfg.FilterRule
		probes []eval.Probe
		want   []eval.ProbeGap
	}{
		{
			name:  "single uncovered port",
			rules: map[uint64][]tailcfg.FilterRule{2: {gapRule([]int{6}, "100.64.0.2/32", 9000, 9000)}},
			want: []eval.ProbeGap{{
				Proto: "tcp", Ports: "9000",
				Suggested: eval.Probe{Name: "tcp:9000", Proto: "tcp", Port: 9000},
				Dsts:      []uint64{2},
			}},
		},
		{
			name:   "port covered by a probe",
			rules:  map[uint64][]tailcfg.FilterRule{2: {gapRule([]int{6}, "100.64.0.2/32", 443, 443)}},
			probes: gapProbes,
		},
		{
			name:  "port range suggests its first port",
			rules: map[uint64][]tailcfg.FilterRule{2: {gapRule([]int{6}, "100.64.0.2/32", 8000, 8999)}},
			want: []eval.ProbeGap{{
				Proto: "tcp", Ports: "8000-8999",
				Suggested: eval.Probe{Name: "tcp:8000", Proto: "tcp", Port: 8000},
				Dsts:      []uint64{2},
			}},
		},
		{
			name:   "probe inside a range covers it",
			rules:  map[uint64][]tailcfg.FilterRule{2: {gapRule([]int{6}, "100.64.0.2/32", 8000, 8999)}},
			probes: []eval.Probe{{Name: "metrics", Proto: "tcp", Port: 8443}},
		},
		{
			// No udp probe at all: the wildcard range has nothing inside it.
			name:   "wildcard ports on a protocol with no probe",
			rules:  map[uint64][]tailcfg.FilterRule{2: {gapRule([]int{17}, "100.64.0.2/32", 0, 65535)}},
			probes: []eval.Probe{{Name: "https", Proto: "tcp", Port: 443}, {Name: "icmp", Proto: "icmp"}},
			want: []eval.ProbeGap{{
				Proto: "udp", Ports: "*",
				Suggested: eval.Probe{Name: "udp", Proto: "udp"},
				Dsts:      []uint64{2},
			}},
		},
		{
			name:   "wildcard ports covered by any probe of the protocol",
			rules:  map[uint64][]tailcfg.FilterRule{2: {gapRule([]int{6}, "100.64.0.2/32", 0, 65535)}},
			probes: gapProbes,
		},
		{
			name:   "empty IPProto means the default protocol set",
			rules:  map[uint64][]tailcfg.FilterRule{2: {gapRule(nil, "100.64.0.2/32", 9000, 9000)}},
			probes: gapProbes,
			want: []eval.ProbeGap{
				{
					Proto: "tcp", Ports: "9000",
					Suggested: eval.Probe{Name: "tcp:9000", Proto: "tcp", Port: 9000},
					Dsts:      []uint64{2},
				},
				{
					Proto: "udp", Ports: "9000",
					Suggested: eval.Probe{Name: "udp:9000", Proto: "udp", Port: 9000},
					Dsts:      []uint64{2},
				},
				{
					Proto: "icmpv6", Ports: "*",
					Suggested: eval.Probe{Name: "icmpv6", Proto: "icmpv6"},
					Dsts:      []uint64{2},
				},
			},
		},
		{
			name:   "capability-only grant is skipped",
			rules:  map[uint64][]tailcfg.FilterRule{2: {capRule()}},
			probes: gapProbes,
		},
		{
			name: "one port on two devices merges into one gap",
			rules: map[uint64][]tailcfg.FilterRule{
				3: {gapRule([]int{6}, "100.64.0.3/32", 9000, 9000)},
				2: {gapRule([]int{6}, "100.64.0.2/32", 9000, 9000)},
			},
			want: []eval.ProbeGap{{
				Proto: "tcp", Ports: "9000",
				Suggested: eval.Probe{Name: "tcp:9000", Proto: "tcp", Port: 9000},
				Dsts:      []uint64{2, 3},
			}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			probes := tc.probes
			if probes == nil {
				probes = gapProbes
			}
			if got := probeGaps(tc.rules, probes); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("probeGaps = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestProbeGaps_Capped(t *testing.T) {
	rules := map[uint64][]tailcfg.FilterRule{}
	for p := uint16(10000); p < 10000+maxProbeGaps+5; p++ {
		rules[2] = append(rules[2], gapRule([]int{6}, "100.64.0.2/32", p, p))
	}
	got := probeGaps(rules, gapProbes)
	if len(got) != maxProbeGaps {
		t.Fatalf("got %d gaps, want the cap of %d", len(got), maxProbeGaps)
	}
	// The cap keeps the lowest ports: the list is sorted before truncation.
	if got[0].Ports != "10000" || got[maxProbeGaps-1].Ports != "10019" {
		t.Errorf("capped gaps = %s..%s, want 10000..10019", got[0].Ports, got[maxProbeGaps-1].Ports)
	}
}

// A plain service policy raises the gaps its proto-less acl really carries
// (an acl dst with no proto grants the default protocol set), and adding a
// suggested probe closes that gap.
func TestEvaluate_ProbeGaps(t *testing.T) {
	const policy = `
{
  "tagOwners": { "tag:web": ["alice@example.com"] },
  "acls": [
    { "action": "accept", "src": ["alice@example.com"], "dst": ["tag:web:9000"] }
  ]
}`
	req := eval.Request{
		Policy:   policy,
		Snapshot: threeNode(),
		Probes: []eval.Probe{
			{Name: "https", Proto: "tcp", Port: 443},
			{Name: "icmp", Proto: "icmp"},
		},
	}

	want := []eval.ProbeGap{
		{
			Proto: "tcp", Ports: "9000",
			Suggested: eval.Probe{Name: "tcp:9000", Proto: "tcp", Port: 9000},
			Dsts:      []uint64{2},
		},
		{
			Proto: "udp", Ports: "9000",
			Suggested: eval.Probe{Name: "udp:9000", Proto: "udp", Port: 9000},
			Dsts:      []uint64{2},
		},
		{
			Proto: "icmpv6", Ports: "*",
			Suggested: eval.Probe{Name: "icmpv6", Proto: "icmpv6"},
			Dsts:      []uint64{2},
		},
	}
	res := New().Evaluate(req)
	if !reflect.DeepEqual(res.ProbeGaps, want) {
		t.Errorf("probeGaps = %+v, want %+v", res.ProbeGaps, want)
	}

	// Adding the suggested probe closes its gap; the other protocols the
	// proto-less acl granted stay unprobed.
	req.Probes = append(req.Probes, want[0].Suggested)
	got := New().Evaluate(req).ProbeGaps
	if len(got) != 2 || got[0].Proto != "udp" || got[1].Proto != "icmpv6" {
		t.Errorf("probeGaps after adding tcp:9000 = %+v, want the udp and icmpv6 gaps", got)
	}

	// Capability-only grants never raise gaps.
	appOnly := New().Evaluate(eval.Request{
		Policy: `
{
  "tagOwners": { "tag:web": ["alice@example.com"] },
  "grants": [
    { "src": ["alice@example.com"], "dst": ["tag:web"],
      "app": { "example.com/cap/admin": [{ "role": "admin" }] } }
  ]
}`,
		Snapshot: threeNode(),
		Probes:   req.Probes,
	})
	if appOnly.ProbeGaps != nil {
		t.Errorf("capability-only grant probeGaps = %+v, want none", appOnly.ProbeGaps)
	}
}
