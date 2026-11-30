package main

import "testing"

func TestOptionOrder(t *testing.T) {
	a, b := optionOrder(7, 42, 4), optionOrder(7, 42, 4)
	if len(a) != 4 || a[0] != b[0] || a[1] != b[1] || a[2] != b[2] || a[3] != b[3] {
		t.Fatalf("order must be stable within an attempt: %v %v", a, b)
	}
	seen := map[int]bool{}
	for _, v := range a {
		seen[v] = true
	}
	if len(seen) != 4 {
		t.Fatalf("not a permutation: %v", a)
	}
	differs := false
	for att := int64(8); att < 20 && !differs; att++ {
		o := optionOrder(att, 42, 4)
		differs = o[0] != a[0] || o[1] != a[1] || o[2] != a[2]
	}
	if !differs {
		t.Fatal("retakes should get a different order")
	}
	if displayIndex(a, a[2]) != 2 {
		t.Fatal("displayIndex should invert the order")
	}
}
