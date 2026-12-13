package roles

import (
	"reflect"
	"testing"
)

func graphRoles() []*Role {
	return []*Role{
		{ID: "child", Name: "child", IsEnabled: true, RoleIDs: []string{"parent"}},
		{ID: "parent", Name: "parent", IsEnabled: true, RoleIDs: []string{"grand"}},
		{ID: "grand", Name: "grand", IsEnabled: true},
		{ID: "disabled-parent", Name: "disabled-parent", IsEnabled: false, RoleIDs: []string{"grand"}},
		{ID: "cut", Name: "cut", IsEnabled: true, RoleIDs: []string{"disabled-parent"}},
		{ID: "other", Name: "other", IsEnabled: true},
	}
}

func TestGraphExpandsEnabledAncestorsAndStopsAtDisabledNode(t *testing.T) {
	graph := NewGraph(graphRoles())
	got := graph.ExpandEnabledNames([]string{"child"})
	want := []string{"child", "grand", "parent"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("child closure = %v, want %v", got, want)
	}
	got = graph.ExpandEnabledNames([]string{"cut"})
	want = []string{"cut"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("disabled-parent closure = %v, want %v", got, want)
	}
}

func TestGraphRejectsMissingForeignParentAndCycle(t *testing.T) {
	graph := NewGraph(graphRoles())
	if missing, cycle := graph.ValidateParents("child", []string{"foreign"}); !missing || cycle {
		t.Fatalf("foreign parent = missing %v cycle %v, want true/false", missing, cycle)
	}
	if missing, cycle := graph.ValidateParents("grand", []string{"child"}); missing || !cycle {
		t.Fatalf("cycle = missing %v cycle %v, want false/true", missing, cycle)
	}
	if missing, cycle := graph.ValidateParents("child", []string{"parent"}); missing || cycle {
		t.Fatalf("existing acyclic parent rejected: %v/%v", missing, cycle)
	}
}

func TestGraphInheritanceEdgesUseNamesAndCutDisabledNodes(t *testing.T) {
	edges := NewGraph(graphRoles()).InheritanceEdges()
	want := [][2]string{{"child", "parent"}, {"parent", "grand"}}
	if !reflect.DeepEqual(edges, want) {
		t.Fatalf("inheritance edges = %v, want %v", edges, want)
	}
}

func TestGraphAffectedByIncludesDescendants(t *testing.T) {
	graph := NewGraph(graphRoles())
	got := graph.AffectedBy("parent")
	want := []string{"child", "parent"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("affected by parent = %v, want %v", got, want)
	}
}

func TestWithoutParentOnlyRemovesTargetEdge(t *testing.T) {
	role := &Role{ID: "child", RoleIDs: []string{"parent", "other"}}
	got := WithoutParent(role, "parent")
	if !reflect.DeepEqual(got.RoleIDs, []string{"other"}) {
		t.Fatalf("remaining parents = %v, want [other]", got.RoleIDs)
	}
	if !reflect.DeepEqual(role.RoleIDs, []string{"parent", "other"}) {
		t.Fatalf("original role mutated: %v", role.RoleIDs)
	}
}
