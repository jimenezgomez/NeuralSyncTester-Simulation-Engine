package registry

import (
	"reflect"
	"testing"
)

func TestRegistry(t *testing.T) {
	r := New[int]("number")
	r.Register("RANDOM-WALK", 1, "RANDOM", "RANDOMWALK")
	r.Register("HEBBIAN", 2)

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

func TestRegisterDuplicatePanics(t *testing.T) {
	r := New[int]("number")
	r.Register("A_B", 1)
	defer func() {
		if recover() == nil {
			t.Error("registering an equivalent name twice must panic")
		}
	}()
	r.Register("a-b", 2) // same key as A_B
}
