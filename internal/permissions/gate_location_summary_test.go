package permissions

// Fix round 1 (P2-2): the approval card for location tools must
// show every egress argument — centre coordinates / near name /
// radius, route destination + mode — like web_fetch shows its
// URL. Approving "place_nearby: mosque" must not hide WHERE the
// coordinates being sent actually are.

import (
	"strings"
	"testing"
)

func TestRequestSummaryLocationEgressArgs(t *testing.T) {
	cases := []struct {
		tool string
		args string
		want []string
	}{
		{"place_nearby", `{"category":"mosque","lat":1.335,"lon":103.909,"radius_m":3000}`,
			[]string{"mosque", "1.335", "103.909", "3000"}},
		{"place_nearby", `{"category":"atm","near":"Kaki Bukit Singapore"}`,
			[]string{"atm", "Kaki Bukit Singapore"}},
		{"place_search", `{"query":"CDC Ubi","lat":1.335,"lon":103.909}`,
			[]string{"CDC Ubi", "1.335", "103.909"}},
		{"place_search", `{"query":"mosque","near":"Tampines"}`,
			[]string{"mosque", "Tampines"}},
		{"route", `{"from":"Kaki Bukit","to":"CDC Ubi","mode":"drive"}`,
			[]string{"Kaki Bukit", "CDC Ubi", "drive"}},
		{"reverse_geocode", `{"lat":1.335,"lon":103.909}`,
			[]string{"1.335", "103.909"}},
		{"geocode", `{"address":"CDC Ubi Singapore"}`,
			[]string{"CDC Ubi Singapore"}},
	}
	for _, tc := range cases {
		got := RequestSummary(tc.tool, tc.args)
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Errorf("RequestSummary(%s, %s) = %q, missing egress arg %q", tc.tool, tc.args, got, want)
			}
		}
		// The persisted summary must carry the same egress args,
		// never raw JSON and never less than the live card.
		persisted := persistedSummary(tc.tool, tc.args, nil)
		for _, want := range tc.want {
			if !strings.Contains(persisted, want) {
				t.Errorf("persistedSummary(%s, %s) = %q, missing egress arg %q", tc.tool, tc.args, persisted, want)
			}
		}
	}
}

// A long from/query must not truncate the destination/centre off
// the card: every egress field stays visible.
func TestRequestSummaryLocationLongFieldsStillShowEgress(t *testing.T) {
	long := strings.Repeat("x", 200)
	got := RequestSummary("route", `{"from":"`+long+`","to":"CDC Ubi","mode":"walk"}`)
	if !strings.Contains(got, "CDC Ubi") || !strings.Contains(got, "walk") {
		t.Errorf("route summary hid destination/mode behind long from: %q", got)
	}
	got = RequestSummary("place_search", `{"query":"`+long+`","lat":1.335,"lon":103.909}`)
	if !strings.Contains(got, "1.335") || !strings.Contains(got, "103.909") {
		t.Errorf("place_search summary hid centre behind long query: %q", got)
	}
}
