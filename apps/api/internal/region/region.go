// Package region knows the database regions a multi-region CockroachDB
// deployment places data in, and which of them a project lives in.
//
// A project's home region is chosen when it is created and defaults to the
// database's primary region. It is carried in the project's id, in the
// character a regional table reads a row's region from (see
// [idgen.ULID.SetRegion]); the rows a project's users make (users, sessions,
// tokens, ...) get ids with the same character, so they are placed in the
// project's home region. On any other database there are no regions, and
// projects have none.
package region

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
)

// Env lists the database's regions with the code ids carry for each, the
// primary region first: "E=aws-eu-central-1,N=aws-us-east-1". The migration
// makes the database multi-region from it (CockroachDB POC).
const Env = "ZITADEL_CRDB_REGIONS"

// Codes are the codes the regional schema reads; an id whose region
// character is none of them, as an id minted without a region is, belongs
// to the region of code E. They are Crockford base32 characters (no I, L, O
// or U), as a ULID's are. The POC names them after the AWS regions of its
// cluster: E Frankfurt, D Dublin, K London (United Kingdom), N Virginia,
// H Ohio, W Oregon, A Singapore, M Mumbai, J Jakarta.
var Codes = []string{"E", "D", "K", "N", "H", "W", "A", "M", "J"}

// SuperEnv groups the regions into super regions, each a list of codes
// joined by "+": "eu=E+D+K,us=N+H+W,ap=A+M+J". A super region keeps every
// replica of the rows homed in one of its regions inside it, and the
// database survives the loss of one of its regions (CockroachDB POC).
const SuperEnv = "ZITADEL_CRDB_SUPER_REGIONS"

// LabelEnv names the super regions for people, as the residency a customer
// picks: "eu=Europe (EU + UK),us=United States". A super region it leaves
// out is shown by its name in upper case ("EU").
const LabelEnv = "ZITADEL_CRDB_RESIDENCY_LABELS"

// codeIndexFromEnd is where the region character sits, counted from the end
// of an id: the first random character of its 26-character ULID
// (idgen.RegionCodeIndex), as the regional schema reads it with
// substr(id, length(id) - 15, 1).
const codeIndexFromEnd = 16

// Region is one region of the database.
type Region struct {
	// Name is the database's name for the region, such as aws-eu-central-1.
	Name string
	// Code is the character ids placed in the region carry.
	Code string
	// Primary says it is the database's primary region, where a project
	// lives unless it is created elsewhere.
	Primary bool
	// Super is the super region the region belongs to, such as eu, or ""
	// without super regions ([SuperEnv]).
	Super string
	// Residency is the super region as a customer reads it, from
	// [LabelEnv] or else Super in upper case; "" without super regions.
	Residency string
}

// parseLabels reads a list in the form of [LabelEnv]; a malformed entry is
// left out, and its super region shown by name.
func parseLabels(spec string) map[string]string {
	labels := map[string]string{}
	for _, pair := range strings.Split(spec, ",") {
		name, label, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if ok && name != "" && strings.TrimSpace(label) != "" {
			labels[name] = strings.TrimSpace(label)
		}
	}
	return labels
}

// ParseSuper reads a list in the form of [SuperEnv] into the super region of
// each code.
func ParseSuper(spec string) (map[string]string, error) {
	supers := map[string]string{}
	if strings.TrimSpace(spec) == "" {
		return supers, nil
	}
	for _, group := range strings.Split(spec, ",") {
		name, codes, ok := strings.Cut(strings.TrimSpace(group), "=")
		if !ok || name == "" || codes == "" || strings.ContainsAny(name, `"'`) {
			return nil, fmt.Errorf("%s: %q is not name=code+code", SuperEnv, group)
		}
		for _, code := range strings.Split(codes, "+") {
			if !slices.Contains(Codes, code) {
				return nil, fmt.Errorf("%s: code %q is none of %v", SuperEnv, code, Codes)
			}
			if _, dup := supers[code]; dup {
				return nil, fmt.Errorf("%s: code %q is in two super regions", SuperEnv, code)
			}
			supers[code] = name
		}
	}
	return supers, nil
}

// Parse reads a list in the form of [Env].
func Parse(spec string) ([]Region, error) {
	var regions []Region
	for _, pair := range strings.Split(spec, ",") {
		code, name, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if !ok || code == "" || name == "" || strings.ContainsAny(name, `"'`) {
			return nil, fmt.Errorf("%s: %q is not code=region", Env, pair)
		}
		if !slices.Contains(Codes, code) {
			return nil, fmt.Errorf("%s: code %q is none of %v", Env, code, Codes)
		}
		regions = append(regions, Region{Name: name, Code: code, Primary: len(regions) == 0})
	}
	return regions, nil
}

// configured is the deployment's regions, read once from [Env]; a variable
// so tests can set it.
var configured = sync.OnceValue(load)

func load() []Region {
	spec := os.Getenv(Env)
	if spec == "" {
		return nil
	}
	regions, err := Parse(spec)
	if err != nil {
		// The migration refuses the same list before the server serves.
		return nil
	}
	supers, err := ParseSuper(os.Getenv(SuperEnv))
	if err != nil {
		return regions
	}
	labels := parseLabels(os.Getenv(LabelEnv))
	for i := range regions {
		super := supers[regions[i].Code]
		regions[i].Super = super
		if super == "" {
			continue
		}
		regions[i].Residency = labels[super]
		if regions[i].Residency == "" {
			regions[i].Residency = strings.ToUpper(super)
		}
	}
	return regions
}

// Reload reads [Env] again; tests that set it call it, and again when they
// end.
func Reload() {
	configured = sync.OnceValue(load)
}

// List returns the deployment's regions, the primary one first, or none when
// the database is not a multi-region CockroachDB.
func List() []Region {
	return slices.Clone(configured())
}

// Enabled says the deployment places data in regions.
func Enabled() bool {
	return len(configured()) > 0
}

// Primary returns the database's primary region, or false without regions.
func Primary() (Region, bool) {
	regions := configured()
	if len(regions) == 0 {
		return Region{}, false
	}
	return regions[0], true
}

// ByCode returns the region of code.
func ByCode(code string) (Region, bool) {
	for _, r := range configured() {
		if r.Code == code {
			return r, true
		}
	}
	return Region{}, false
}

// Siblings returns the other regions of code's super region, in the order
// [Env] lists them: where its rows' leases move when its region is down.
func Siblings(code string) []Region {
	home, ok := ByCode(code)
	if !ok || home.Super == "" {
		return nil
	}
	var out []Region
	for _, r := range configured() {
		if r.Super == home.Super && r.Code != code {
			out = append(out, r)
		}
	}
	return out
}

// ByName returns the region the database calls name.
func ByName(name string) (Region, bool) {
	for _, r := range configured() {
		if r.Name == name {
			return r, true
		}
	}
	return Region{}, false
}

// OfID returns the region a row with this id is placed in, as the regional
// schema derives it: the code in the id, or E's region for any other
// character, or the primary region for a code the deployment has no region
// for. False without regions.
func OfID(id string) (Region, bool) {
	regions := configured()
	if len(regions) == 0 {
		return Region{}, false
	}
	code := "E"
	if len(id) >= codeIndexFromEnd {
		if c := id[len(id)-codeIndexFromEnd : len(id)-codeIndexFromEnd+1]; slices.Contains(Codes, c) {
			code = c
		}
	}
	for _, r := range regions {
		if r.Code == code {
			return r, true
		}
	}
	return regions[0], true
}

// CodeOfProject returns the code the ids of rows made in a project carry, so
// that they are placed in the project's home region: "" without regions, and
// without a project, which leaves the code to the region serving the request.
func CodeOfProject(projectID string) string {
	if projectID == "" {
		return ""
	}
	r, ok := OfID(projectID)
	if !ok {
		return ""
	}
	return r.Code
}

// Place returns id with the region code of anchor, the id of a project or of
// a row placed in one (a user's, a session's), so that the row id names is
// placed in the same region. Without regions, or without an anchor, it
// returns id as it is.
func Place(id, anchor string) string {
	code := CodeOfProject(anchor)
	if code == "" || len(id) < codeIndexFromEnd {
		return id
	}
	i := len(id) - codeIndexFromEnd
	return id[:i] + code + id[i+1:]
}
