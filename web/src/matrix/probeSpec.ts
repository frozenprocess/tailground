import type { Probe } from "../engine/types";

// Protocols that carry L4 ports. Everything else is a bare protocol probe.
const PORT_PROTOS = new Set(["tcp", "udp", "sctp", "dccp"]);
// Port-less protocols we accept by name (mirrors engine `protoOf` / tailscale's
// ipproto). Raw IANA numbers are handled via the "ip:<n>" form.
const PROTO_NAMES = new Set([
  "icmp", "icmpv6", "igmp", "gre", "esp", "ah", "egp", "igp", "ipv4", "ip-in-ip",
  "ipip", "tsmp",
]);

/**
 * Parse a probe spec:
 *   "443" / "tcp:443" / "udp:53" / "sctp:9899"   L4 port probes
 *   "icmp" / "icmpv6" / "gre" / "esp" / "ipv4"   bare protocol probes
 *   "ip:47" / "ip:112"                           raw IANA protocol number 0-255
 */
export function parseProbe(input: string): Probe | null {
  const s = input.trim().toLowerCase();
  if (!s) return null;

  const raw = s.match(/^(?:ip|proto):(\d{1,3})$/);
  if (raw) {
    const n = parseInt(raw[1], 10);
    if (n < 0 || n > 255) return null;
    return { name: `ip:${n}`, proto: String(n) };
  }

  const withPort = s.match(/^([a-z][a-z-]*):(\d{1,5})$/);
  if (withPort) {
    const proto = withPort[1];
    const port = parseInt(withPort[2], 10);
    if (!PORT_PROTOS.has(proto) || port < 1 || port > 65535) return null;
    return { name: `${proto}:${port}`, proto, port };
  }

  if (/^\d{1,5}$/.test(s)) {
    const port = parseInt(s, 10);
    if (port < 1 || port > 65535) return null;
    return { name: `tcp:${port}`, proto: "tcp", port };
  }

  if (PROTO_NAMES.has(s)) return { name: s, proto: s };

  return null;
}

/** Two probes name the same evaluation: the same name, or the same
 *  (protocol, port) pair under different names. */
export function sameProbe(a: Probe, b: Probe): boolean {
  return a.name === b.name || (a.proto === b.proto && (a.port ?? 0) === (b.port ?? 0));
}

/** `existing` plus every probe in `add` that isn't already there — by name or
 *  (protocol, port). Used when adding a probe programmatically (the probe-gap
 *  notice); the editor's manual add dedupes by name only, so a user can still
 *  enter a second name for the same port on purpose. */
export function addProbes(existing: Probe[], add: Probe[]): Probe[] {
  const out = existing.slice();
  for (const p of add) {
    if (!out.some((q) => sameProbe(q, p))) out.push(p);
  }
  return out;
}
