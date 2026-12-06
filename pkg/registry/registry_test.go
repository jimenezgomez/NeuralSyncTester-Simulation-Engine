package registry

import (
	"reflect"
	"testing"
)

func TestRegistry(t *testing.T) {
	r := New[int]("number")
	r.Register("RANDOM-WALK", 1, Meta{Aliases: []string{"RANDOM", "RANDOMWALK"}, Engines: CudaMtpm})
	r.Register("HEBBIAN", 2, Meta{})

	for _, name := range []string{"RANDOM-WALK", "random walk", "Random_Walk", "random", "RandomWalk"} {
		v, canonical, err := r.Get(name)
		if err != nil || v != 1 || canonical != "RANDOM-WALK" {
			t.Errorf("Get(%q) = %d, %q, %v; want 1, RANDOM-WALK", name, v, canonical, err)
		}
	}
	if _, _, err := r.Get("ANTI-HEBBIAN"); err == nil {
		t.Error("unknown name must fail")
	}
	if got, want := r.Names(), []string{"HEBBIAN", "RANDOM-WALK"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Names() = %v, want %v", got, want)
	}
}

func TestMeta(t *testing.T) {
	r := New[int]("number")
	r.Register("A", 1, Meta{Engines: CudaMtpm, Description: "first"})
	r.Register("B", 2, Meta{})

	info, err := r.Info("a")
	if err != nil || info.Name != "A" || !info.Meta.Supports(EngineCudaMtpm) || info.Meta.Description != "first" {
		t.Errorf("Info(a) = %+v, %v", info, err)
	}
	if info, _ := r.Info("B"); info.Meta.Supports(EngineCudaMtpm) {
		t.Error("B declares no other engine")
	}
	if list := r.List(); len(list) != 2 || list[0].Name != "A" || list[1].Name != "B" {
		t.Errorf("List() = %+v", list)
	}
}

func TestRegisterDuplicatePanics(t *testing.T) {
	r := New[int]("number")
	r.Register("A_B", 1, Meta{})
	defer func() {
		if recover() == nil {
			t.Error("registering an equivalent name twice must panic")
		}
	}()
	r.Register("a-b", 2, Meta{}) // same key as A_B
}
