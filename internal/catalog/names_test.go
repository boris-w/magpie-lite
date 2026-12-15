package catalog

import (
	"reflect"
	"slices"
	"testing"
)

func TestDecorateAvoidsNameCollisions(t *testing.T) {
	known := []Model{{ID: "flash", Name: "Flash", Context: 1000000}, {ID: "fast", Name: "Flash", Context: 1000000}}
	for _, explicit := range []bool{false, true} {
		in := []Model{{ID: "vendor/flash", Name: "vendor/flash"}, {ID: "vendor/fast", Name: "vendor/fast"}}
		want := slices.Clone(in)
		if explicit {
			in[0].Name, want[0].Name = "Flash", "Flash"
		}
		for i := range want {
			want[i].Context = 1000000
		}
		for _, reverse := range []bool{false, true} {
			if reverse {
				slices.Reverse(in)
				slices.Reverse(want)
			}
			before := slices.Clone(in)
			if got := Decorate(in, known); !reflect.DeepEqual(got, want) {
				t.Errorf("Decorate(%+v) = %+v, want %+v", in, got, want)
			}
			if !reflect.DeepEqual(in, before) {
				t.Errorf("input changed: %+v", in)
			}
		}
	}
}
