package permissions

// Consented origin on the approval card: origin:"shared" /
// from:"shared" means the owner's shared coordinates leave the
// machine to the map provider. The card must say so in words —
// approving "place_nearby: mosque" must not hide that his own
// location is the centre being sent. Coordinates themselves are
// not in the args (by design), so the words are the egress
// disclosure.

import (
	"strings"
	"testing"
)

func TestRequestSummarySharedOriginEgress(t *testing.T) {
	cases := []struct{ tool, args string }{
		{"place_nearby", `{"category":"mosque","origin":"shared","radius_m":3000}`},
		{"place_search", `{"query":"mosque","origin":"shared"}`},
		{"route", `{"from":"shared","to":"CDC Ubi","mode":"walk"}`},
	}
	for _, tc := range cases {
		got := RequestSummary(tc.tool, tc.args)
		if !strings.Contains(got, "your shared location") {
			t.Errorf("RequestSummary(%s, %s) = %q, want shared-location egress named", tc.tool, tc.args, got)
		}
		if persisted := persistedSummary(tc.tool, tc.args, nil); !strings.Contains(persisted, "your shared location") {
			t.Errorf("persistedSummary(%s, %s) = %q, want shared-location egress named", tc.tool, tc.args, persisted)
		}
	}
}
