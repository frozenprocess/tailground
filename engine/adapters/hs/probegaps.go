package hs

import (
	"cmp"
	"maps"
	"slices"
	"strconv"

	"tailscale.com/tailcfg"
	"tailscale.com/types/ipproto"

	"github.com/frozenprocess/tailground/engine/eval"
)

// maxProbeGaps caps the reported gap list: a policy granting hundreds of
// distinct uncovered ranges would otherwise flood the notice pane.
const maxProbeGaps = 20

// The port range Tailscale compiles for a destination with no port
// specification: every port.
const (
	wildcardFirst = 0
	wildcardLast  = 65535
)

// gapKey is one granted (protocol, port range) pair.
type gapKey struct {
	proto ipproto.Proto
	first uint16
	last  uint16
}

// probeGaps reports the granted protocol/port combinations in rules that no
// probe in probes exercises. rules is keyed by the device whose compiled
// packet filter carries the rule, so a rule counts only when the policy
// grants traffic to a device in the snapshot. Combinations found on several
// devices merge into one gap carrying every device; the list is sorted for
// stable output and capped at maxProbeGaps entries.
func probeGaps(rules map[uint64][]tailcfg.FilterRule, probes []eval.Probe) []eval.ProbeGap {
	dsts := map[gapKey]map[uint64]bool{}
	for _, id := range slices.Sorted(maps.Keys(rules)) {
		for _, rule := range rules[id] {
			if len(rule.DstPorts) == 0 {
				continue // capability-only rule (an app grant): no ports to exercise
			}
			for _, proto := range ruleProtos(rule.IPProto) {
				for _, d := range rule.DstPorts {
					first, last := d.Ports.First, d.Ports.Last
					if !portful(proto) {
						// A protocol without ports ignores the rule's port
						// range: any packet of that protocol is governed by
						// the rule, so the gap is protocol-wide.
						first, last = wildcardFirst, wildcardLast
					}
					key := gapKey{proto: proto, first: first, last: last}
					if covered(probes, key) {
						continue
					}
					if dsts[key] == nil {
						dsts[key] = map[uint64]bool{}
					}
					dsts[key][id] = true
				}
			}
		}
	}
	if len(dsts) == 0 {
		return nil
	}
	keys := slices.SortedFunc(maps.Keys(dsts), compareGapKeys)
	out := make([]eval.ProbeGap, 0, min(len(keys), maxProbeGaps))
	for _, key := range keys {
		if len(out) == maxProbeGaps {
			break
		}
		out = append(out, eval.ProbeGap{
			Proto:     protoName(key.proto),
			Ports:     key.ports(),
			Suggested: suggestedProbe(key),
			Dsts:      slices.Sorted(maps.Keys(dsts[key])),
		})
	}
	return out
}

// compareGapKeys orders gaps by protocol number, then port range, so the
// output does not depend on map iteration order.
func compareGapKeys(a, b gapKey) int {
	if c := cmp.Compare(a.proto, b.proto); c != 0 {
		return c
	}
	if c := cmp.Compare(a.first, b.first); c != 0 {
		return c
	}
	return cmp.Compare(a.last, b.last)
}

// ruleProtos expands a rule's IPProto list into protocol numbers. An empty
// list means the packet filter's default set (TCP, UDP, ICMPv4, ICMPv6) — the
// same expansion filter.MatchesFromFilterRules applies when matching.
func ruleProtos(list []int) []ipproto.Proto {
	if len(list) == 0 {
		return []ipproto.Proto{ipproto.TCP, ipproto.UDP, ipproto.ICMPv4, ipproto.ICMPv6}
	}
	out := make([]ipproto.Proto, 0, len(list))
	for _, n := range list {
		if n >= 0 && n <= 0xff {
			out = append(out, ipproto.Proto(n))
		}
	}
	return out
}

// covered reports whether one of the probes exercises the granted
// (protocol, port range) pair: a probe of the same protocol whose port falls
// inside the range. A protocol that carries no ports (icmp, gre, …) is
// covered by any probe of that protocol — its rules carry no meaningful
// ports, and a bare protocol probe tests all of them.
func covered(probes []eval.Probe, key gapKey) bool {
	for _, p := range probes {
		if protoOf(p.Proto) != key.proto {
			continue
		}
		if !portful(key.proto) || (int(key.first) <= p.Port && p.Port <= int(key.last)) {
			return true
		}
	}
	return false
}

// portful reports whether the protocol carries L4 ports — the only protocols
// whose rules are narrowed to a port range. Every other protocol (icmp, gre,
// esp, …) ignores the port field, mirroring the web layer's probe editor,
// which accepts a port only for these.
func portful(p ipproto.Proto) bool {
	switch p {
	case ipproto.TCP, ipproto.UDP, ipproto.SCTP, ipproto.DCCP:
		return true
	default:
		return false
	}
}

// ports renders the key's range the way the wire contract documents it: a
// single port ("9000"), a bounded range ("8000-8999"), or "*" for every port.
func (k gapKey) ports() string {
	switch {
	case k.first == wildcardFirst && k.last == wildcardLast:
		return "*"
	case k.first == k.last:
		return strconv.Itoa(int(k.first))
	default:
		return strconv.Itoa(int(k.first)) + "-" + strconv.Itoa(int(k.last))
	}
}

// suggestedProbe builds a probe that covers key: a bare protocol probe when
// every port is granted or the protocol carries no ports, otherwise the
// range's first port. Names follow the probe editor's convention — "tcp:9000"
// for a port, the protocol name ("icmp") for a bare protocol probe, and
// "ip:47" for a raw protocol number.
func suggestedProbe(key gapKey) eval.Probe {
	proto := protoName(key.proto)
	name := proto
	if _, err := strconv.Atoi(proto); err == nil {
		name = "ip:" + proto // a raw protocol number is named "ip:<n>" in the probe editor
	}
	if !portful(key.proto) || (key.first == wildcardFirst && key.last == wildcardLast) {
		return eval.Probe{Name: name, Proto: proto}
	}
	port := int(key.first)
	if port == 0 {
		port = 1 // a range starting at port 0 has no valid probe port; take the next port inside
	}
	return eval.Probe{Name: name + ":" + strconv.Itoa(port), Proto: proto, Port: port}
}

// protoName names a protocol the way the probe editor accepts it: tailscale's
// preferred IANA name, with the ICMP variants spelled as the editor does.
func protoName(p ipproto.Proto) string {
	switch p {
	case ipproto.ICMPv4:
		return "icmp"
	case ipproto.ICMPv6:
		return "icmpv6"
	default:
		b, err := p.MarshalText()
		if err != nil {
			return strconv.Itoa(int(p))
		}
		return string(b)
	}
}
