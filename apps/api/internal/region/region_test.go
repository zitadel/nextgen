package region

import (
	"strings"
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
	want := []Region{{Name: "aws-eu-central-1", Code: "E", Primary: true}, {Name: "aws-us-east-1", Code: "N"}}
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

func TestSiblingsStayInTheSuperRegion(t *testing.T) {
	t.Setenv(Env, "E=aws-eu-central-1,N=aws-us-east-1,D=aws-eu-west-1,K=aws-eu-west-2,H=aws-us-east-2")
	t.Setenv(SuperEnv, "eu=E+D+K,us=N+H")
	Reload()
	t.Cleanup(Reload)
	var names []string
	for _, r := range Siblings("E") {
		names = append(names, r.Name)
	}
	if strings.Join(names, ",") != "aws-eu-west-1,aws-eu-west-2" {
		t.Fatalf("Siblings(E) = %v", names)
	}
	if r, _ := ByCode("H"); r.Super != "us" {
		t.Fatalf("H is in %q, want us", r.Super)
	}
	for _, bad := range []string{"eu=E+X", "eu=E,us=E", "eu"} {
		if _, err := ParseSuper(bad); err == nil {
			t.Errorf("ParseSuper(%q) took it", bad)
		}
	}
}

// A region reads its super region as a customer would: its label, or else
// its name in upper case; none without super regions.
func TestResidency(t *testing.T) {
	t.Setenv(Env, "E=aws-eu-central-1,N=aws-us-east-1,A=aws-ap-southeast-1")
	t.Setenv(SuperEnv, "eu=E,us=N")
	t.Setenv(LabelEnv, "eu=Europe (EU + UK), bad")
	Reload()
	t.Cleanup(Reload)
	for code, want := range map[string]string{"E": "Europe (EU + UK)", "N": "US", "A": ""} {
		if r, _ := ByCode(code); r.Residency != want {
			t.Errorf("%s residency = %q, want %q", code, r.Residency, want)
		}
	}
}
