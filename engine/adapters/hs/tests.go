package hs

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	hspolicy "github.com/juanfont/headscale/hscontrol/policy"
	policyv2 "github.com/juanfont/headscale/hscontrol/policy/v2"

	"github.com/frozenprocess/tailground/engine/eval"
	"github.com/frozenprocess/tailground/engine/preflight"
)

// policyTests mirrors the `tests` / `sshTests` blocks well enough to enumerate
// each assertion for the tutorial pane.
type policyTests struct {
	Tests []struct {
		Src    string   `json:"src"`
		Proto  string   `json:"proto"`
		Accept []string `json:"accept"`
		Deny   []string `json:"deny"`
	} `json:"tests"`
	SSHTests []struct {
		Src    string   `json:"src"`
		Dst    []string `json:"dst"`
		Accept []string `json:"accept"`
		Deny   []string `json:"deny"`
		Check  []string `json:"check"`
	} `json:"sshTests"`
}

// evalTests runs the policy's own `tests` / `sshTests` blocks (D6) and records a
// per-assertion pass/fail report. It only runs when the policy declares tests.
// Each failing assertion also becomes a "policy" error diagnostic located in
// rawPolicy (the user's text), because Tailscale rejects a policy whose tests
// fail. cleanedPolicy is the preflight output the assertions are read from.
func evalTests(pm hspolicy.PolicyManager, cleanedPolicy, rawPolicy string, res *eval.Result) {
	var pt policyTests
	if err := json.Unmarshal([]byte(cleanedPolicy), &pt); err != nil {
		return
	}
	if len(pt.Tests) == 0 && len(pt.SSHTests) == 0 {
		return
	}

	v2pm, ok := pm.(*policyv2.PolicyManager)
	if !ok {
		return
	}

	report := &eval.TestReport{}

	if len(pt.Tests) > 0 {
		testErr := v2pm.RunTests()
		g := &eval.TestGroup{Passed: testErr == nil}
		var ptrs []string // JSON pointer of each case, parallel to g.Cases
		for i, t := range pt.Tests {
			for j, dst := range t.Accept {
				g.Cases = append(g.Cases, eval.TestCase{
					Label: t.Src + " → " + dst, Expect: expectReachable, Pass: true,
				})
				ptrs = append(ptrs, fmt.Sprintf("/%s/%d/accept/%d", testsKey, i, j))
			}
			for j, dst := range t.Deny {
				g.Cases = append(g.Cases, eval.TestCase{
					Label: t.Src + " → " + dst, Expect: expectBlocked, Pass: true,
				})
				ptrs = append(ptrs, fmt.Sprintf("/%s/%d/deny/%d", testsKey, i, j))
			}
		}
		if !g.Passed {
			attributeACLFailures(testErr, g)
		}
		report.ACL = g
		res.Diagnostics = append(res.Diagnostics, testDiags(rawPolicy, testsKey, g, ptrs)...)
	}

	if len(pt.SSHTests) > 0 {
		sshErr := v2pm.RunSSHTests()
		g := &eval.TestGroup{Passed: sshErr == nil}
		var ptrs []string // JSON pointer of each case, parallel to g.Cases
		for i, t := range pt.SSHTests {
			dstLabel := strings.Join(t.Dst, ", ")
			add := func(field string, users []string, expect string) {
				for j, u := range users {
					g.Cases = append(g.Cases, eval.TestCase{
						Label:  t.Src + " → " + dstLabel + " as " + displayUser(u),
						Expect: expect, Pass: true,
					})
					ptrs = append(ptrs, fmt.Sprintf("/%s/%d/%s/%d", sshTestsKey, i, field, j))
				}
			}
			add("accept", t.Accept, expectReachable)
			add("deny", t.Deny, expectBlocked)
			add("check", t.Check, expectViaCheck)
		}
		if !g.Passed {
			attributeSSHFailures(sshErr, g)
		}
		// RunSSHTests evaluates the ssh[] block in isolation; it doesn't know
		// that Tailscale SSH still needs the L4 filter to admit tcp/22. When the
		// gated SSH matrix (res.SSH) came back all-deny, no `reachable`/`via
		// check` assertion can actually hold — the port is closed. (Matches the
		// evalSSH tcp/22 gate; see e2e case 35-ssh-needs-l4-port.)
		if g.Passed && sshMatrixAllDeny(res.SSH) {
			g.Passed = false
			for i := range g.Cases {
				if g.Cases[i].Expect != expectBlocked {
					g.Cases[i].Pass = false
					g.Cases[i].Detail = "no rule opens tcp/22 to this destination — Tailscale SSH still needs an L4 grant for port 22"
				}
			}
		}
		report.SSH = g
		res.Diagnostics = append(res.Diagnostics, testDiags(rawPolicy, sshTestsKey, g, ptrs)...)
	}

	res.Tests = report
}

// Policy keys of the self-check blocks, as they appear in JSON pointers.
const (
	testsKey    = "tests"
	sshTestsKey = "sshTests"
)

// TestCase.Expect values.
const (
	expectReachable = "reachable"
	expectBlocked   = "blocked"
	expectViaCheck  = "via check"
)

// testDiags returns one "policy" error diagnostic per failing case in g, located
// at the case's entry in rawPolicy via ptrs (parallel to g.Cases), and one per
// unattributed failure line, located at the block named by key. A failed group
// with nothing to attribute still yields a single diagnostic, so a rejected
// policy never looks clean.
func testDiags(rawPolicy, key string, g *eval.TestGroup, ptrs []string) []eval.Diagnostic {
	if g.Passed {
		return nil
	}
	var out []eval.Diagnostic
	for i, c := range g.Cases {
		if c.Pass {
			continue
		}
		msg := fmt.Sprintf("%s: %s should be %s", key, c.Label, c.Expect)
		if c.Detail != "" {
			msg += " (" + c.Detail + ")"
		}
		d := diag("error", "policy", "%s", msg)
		d.Pointer = preflight.LocatePointer(rawPolicy, ptrs[i])
		out = append(out, d)
	}
	blockPtr := preflight.LocatePointer(rawPolicy, "/"+key)
	for _, ln := range g.RawFailures {
		d := diag("error", "policy", "%s: %s", key, ln)
		d.Pointer = blockPtr
		out = append(out, d)
	}
	if len(out) == 0 {
		d := diag("error", "policy", "%s: the policy's tests fail; Tailscale rejects this policy", key)
		d.Pointer = blockPtr
		out = append(out, d)
	}
	return out
}

// sshMatrixAllDeny reports whether the gated SSH matrix has at least one entry
// and every one of them is "deny" — i.e. the L4 tcp/22 gate (or the ssh[] block
// itself) blocked every probed login.
func sshMatrixAllDeny(m map[string]string) bool {
	if len(m) == 0 {
		return false
	}
	for _, v := range m {
		if v != eval.SSHDeny {
			return false
		}
	}
	return true
}

func displayUser(u string) string {
	if u == "" {
		return `""`
	}
	return u
}

// Failure-line formats come from PolicyTestResults.Errors() /
// SSHPolicyTestResults.Errors() in the vendored v2 package.
var (
	aclFailRe    = regexp.MustCompile(`^(.+?) -> (.+?)(?: \([^)]*\))?: expected (ALLOWED|DENIED), got (ALLOWED|DENIED)$`)
	aclSrcErrRe  = regexp.MustCompile(`^(.+?)(?: \([^)]*\))?: (.+)$`)
	testingDstRe = regexp.MustCompile(`^error testing "(.+?)": (.+)$`)
	sshFailRe    = regexp.MustCompile(`^(.+?)/(.+?) -> (.+?): (.+)$`)
)

func failureLines(err error) []string {
	if err == nil {
		return nil
	}
	var out []string
	for _, ln := range strings.Split(err.Error(), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.HasSuffix(ln, "failed:") || ln == "test(s) failed" {
			continue
		}
		out = append(out, ln)
	}
	return out
}

func attributeACLFailures(err error, g *eval.TestGroup) {
	failCase := func(label, detail string) bool {
		hit := false
		for i := range g.Cases {
			if g.Cases[i].Label == label {
				g.Cases[i].Pass = false
				g.Cases[i].Detail = detail
				hit = true
			}
		}
		return hit
	}
	failSrc := func(src, detail string) bool {
		hit := false
		for i := range g.Cases {
			if strings.HasPrefix(g.Cases[i].Label, src+" → ") {
				g.Cases[i].Pass = false
				g.Cases[i].Detail = detail
				hit = true
			}
		}
		return hit
	}

	for _, ln := range failureLines(err) {
		if m := aclFailRe.FindStringSubmatch(ln); m != nil {
			if failCase(m[1]+" → "+m[2], "expected "+strings.ToLower(m[3])+", got "+strings.ToLower(m[4])) {
				continue
			}
		} else if m := aclSrcErrRe.FindStringSubmatch(ln); m != nil {
			src, rest := m[1], m[2]
			if dm := testingDstRe.FindStringSubmatch(rest); dm != nil {
				if failCase(src+" → "+dm[1], dm[2]) {
					continue
				}
			} else if failSrc(src, rest) {
				continue
			}
		}
		g.RawFailures = append(g.RawFailures, ln)
	}
}

func attributeSSHFailures(err error, g *eval.TestGroup) {
	for _, ln := range failureLines(err) {
		m := sshFailRe.FindStringSubmatch(ln)
		if m == nil {
			g.RawFailures = append(g.RawFailures, ln)
			continue
		}
		src, user, detail := m[1], m[2], m[4]
		// The failure line's dst is a node hostname, not the test's dst alias,
		// so attribute by (src, user) across every case that shares them.
		matched := false
		for i := range g.Cases {
			c := &g.Cases[i]
			if strings.HasPrefix(c.Label, src+" → ") && strings.HasSuffix(c.Label, " as "+user) {
				c.Pass = false
				c.Detail = detail
				matched = true
			}
		}
		if !matched {
			g.RawFailures = append(g.RawFailures, ln)
		}
	}
}
