package dnadata

import "testing"

func TestComplementKeepsColumnOrder(t *testing.T) {
	seq := "ACGTNXYZ"
	got := Complement(seq)
	want := "TGCANNNN"
	if got != want {
		t.Fatalf("Complement(%q) = %q, want %q", seq, got, want)
	}
}

func TestIntervalHalfOpenEdges(t *testing.T) {
	iv := Interval{Start: 10, End: 20}
	if iv.Len() != 10 {
		t.Fatalf("len = %d", iv.Len())
	}
	if !iv.Contains(10) || iv.Contains(20) {
		t.Fatal("interval must be half-open [10,20)")
	}
	if iv.Overlaps(Interval{Start: 20, End: 30}) {
		t.Fatal("touching intervals must not overlap")
	}
	if !iv.Overlaps(Interval{Start: 19, End: 21}) {
		t.Fatal("one shared base must overlap")
	}
}

func TestFeatureSpansWrapParts(t *testing.T) {
	f := Feature{Intervals: []Interval{{Start: 4600, End: 5000}, {Start: 0, End: 300}}}
	if !f.Contains(4999) || !f.Contains(0) || !f.Contains(299) {
		t.Fatal("feature must contain bases of all its parts")
	}
	if f.Contains(300) || f.Contains(4599) {
		t.Fatal("feature must not contain bases between its parts")
	}
	if f.TotalLength() != 700 {
		t.Fatalf("TotalLength = %d", f.TotalLength())
	}
}
