package region

import (
	"testing"
)

func withRegions(t *testing.T, spec string) {
	t.Helper()
	regions, err := Parse(spec)
	if err != nil {
		t.Fatal(err)
	}
	old := configured
	configured = func() []Region { return regions }
	t.Cleanup(func() { configured = old })
}

func TestParseMarksTheFirstRegionPrimary(t *testing.T) {
	regions, err := Parse("E=aws-eu-central-1, N=aws-us-east-1")
	if err != nil {
		t.Fatal(err)
	}
	want := []Region{{"aws-eu-central-1", "E", true}, {"aws-us-east-1", "N", false}}
	if len(regions) != len(want) || regions[0] != want[0] || regions[1] != want[1] {
		t.Fatalf("Parse = %v, want %v", regions, want)
	}
	for _, bad := range []string{"aws-eu-central-1", "X=aws-eu-central-1", "E="} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) took it", bad)
		}
	}
}

func TestOfIDReadsTheRegionAsTheSchemaDoes(t *testing.T) {
	withRegions(t, "E=aws-eu-central-1,N=aws-us-east-1,A=aws-ap-southeast-1")
	for id, want := range map[string]string{
		"user_01JABCDEFGNXXXXXXXXXXXXXXX": "aws-us-east-1",
		"user_01JABCDEFGAXXXXXXXXXXXXXXX": "aws-ap-southeast-1",
		"user_01JABCDEFGEXXXXXXXXXXXXXXX": "aws-eu-central-1",
		// Any other character is E's region, and W has none here: primary.
		"user_01JABCDEFG7XXXXXXXXXXXXXXX": "aws-eu-central-1",
		"user_01JABCDEFGWXXXXXXXXXXXXXXX": "aws-eu-central-1",
		"proj_platform":                   "aws-eu-central-1",
	} {
		got, ok := OfID(id)
		if !ok || got.Name != want {
			t.Errorf("OfID(%q) = %v, %v; want %s", id, got, ok, want)
		}
	}
}

func TestPlaceCopiesTheAnchorsRegion(t *testing.T) {
	withRegions(t, "E=aws-eu-central-1,N=aws-us-east-1")
	project := "proj_01JABCDEFGNXXXXXXXXXXXXXXX"
	got := Place("user_01JZZZZZZZ7YYYYYYYYYYYYYYY", project)
	if got != "user_01JZZZZZZZNYYYYYYYYYYYYYYY" {
		t.Fatalf("Place = %s", got)
	}
	if r, _ := OfID(got); r.Name != "aws-us-east-1" {
		t.Fatalf("placed id is in %s", r.Name)
	}
	if got := Place("user_01JZZZZZZZ7YYYYYYYYYYYYYYY", ""); got != "user_01JZZZZZZZ7YYYYYYYYYYYYYYY" {
		t.Fatalf("Place without anchor changed the id: %s", got)
	}
}

func TestNoRegionsChangesNothing(t *testing.T) {
	old := configured
	configured = func() []Region { return nil }
	t.Cleanup(func() { configured = old })
	if Enabled() || len(List()) != 0 {
		t.Fatal("regions without a list")
	}
	if _, ok := OfID("proj_01JABCDEFGNXXXXXXXXXXXXXXX"); ok {
		t.Fatal("a region without a list")
	}
	if got := Place("user_01JZZZZZZZ7YYYYYYYYYYYYYYY", "proj_01JABCDEFGNXXXXXXXXXXXXXXX"); got != "user_01JZZZZZZZ7YYYYYYYYYYYYYYY" {
		t.Fatalf("Place changed the id: %s", got)
	}
}
