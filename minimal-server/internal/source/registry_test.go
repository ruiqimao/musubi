package source

import (
	"slices"
	"testing"
)

type stubSource struct{ Source }

func TestRegistryOrderLookupAndDuplicates(t *testing.T) {
	reg := NewRegistry()
	a, b := &stubSource{}, &stubSource{}

	if err := reg.Register("first", a); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register("second", b); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register("first", a); err == nil {
		t.Fatal("duplicate source id accepted")
	}

	if !slices.Equal(reg.IDs(), []string{"first", "second"}) {
		t.Fatalf("IDs = %v, want [first second]", reg.IDs())
	}
	if got, ok := reg.Get("first"); !ok || got != a {
		t.Fatalf("Get(first) = (%v, %v)", got, ok)
	}
	if _, ok := reg.Get("missing"); ok {
		t.Fatal("Get(missing) succeeded")
	}
}
