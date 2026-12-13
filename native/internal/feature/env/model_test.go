package env

import "testing"

// An existing variable must only be set when the user actually typed a
// replacement. Touched can linger after the field is cleared again, so an
// empty (or whitespace-only) value must never produce a set that wipes the
// stored secret.
func TestBuildPatchRequestKeepsEmptyReplacementUntouched(t *testing.T) {
	patch, err := BuildPatchRequest(map[string]*Draft{
		"EXISTING_CLEARED": {Touched: true, Value: ""},
		"EXISTING_BLANK":   {Touched: true, Value: "   "},
		"EXISTING_UPDATED": {Touched: true, Value: "new-secret"},
		"NEW_EMPTY":        {IsNew: true, Touched: true, Value: ""},
		"REMOVED":          {Deleted: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	set, _ := patch["set"].([]map[string]string)
	got := make(map[string]string, len(set))
	for _, entry := range set {
		got[entry["name"]] = entry["value"]
	}
	if _, ok := got["EXISTING_CLEARED"]; ok {
		t.Fatal("cleared replacement must not overwrite the stored value")
	}
	if _, ok := got["EXISTING_BLANK"]; ok {
		t.Fatal("blank replacement must not overwrite the stored value")
	}
	if got["EXISTING_UPDATED"] != "new-secret" {
		t.Fatalf("typed replacement missing: %#v", set)
	}
	if _, ok := got["NEW_EMPTY"]; !ok {
		t.Fatal("a staged new variable may hold an empty value")
	}
	unset, _ := patch["unset"].([]string)
	if len(unset) != 1 || unset[0] != "REMOVED" {
		t.Fatalf("unset = %#v", unset)
	}
}
