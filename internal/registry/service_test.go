package registry

import (
	"reflect"
	"testing"

	"github.com/neokarl/sdk-go/contracts"
)

func apis(ids ...string) []contracts.APISpec {
	out := make([]contracts.APISpec, len(ids))
	for i, id := range ids {
		out[i] = contracts.APISpec{ID: id, Method: "GET", Path: "/" + id}
	}
	return out
}

func TestDiffAPIs(t *testing.T) {
	cases := []struct {
		name          string
		old, fresh    []contracts.APISpec
		added, remove []string
	}{
		{"new op added", apis("a", "b"), apis("a", "b", "c"), []string{"c"}, nil},
		{"op removed", apis("a", "b"), apis("a"), nil, []string{"b"}},
		{"added and removed", apis("a", "b"), apis("a", "c"), []string{"c"}, []string{"b"}},
		{"no change", apis("a", "b"), apis("a", "b"), nil, nil},
		{"from empty", nil, apis("a"), []string{"a"}, nil},
		{"sorted output", apis(), apis("z", "a", "m"), []string{"a", "m", "z"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			added, removed := diffAPIs(c.old, c.fresh)
			if len(added) == 0 {
				added = nil
			}
			if len(removed) == 0 {
				removed = nil
			}
			if !reflect.DeepEqual(added, c.added) {
				t.Errorf("added = %v, want %v", added, c.added)
			}
			if !reflect.DeepEqual(removed, c.remove) {
				t.Errorf("removed = %v, want %v", removed, c.remove)
			}
		})
	}
}
