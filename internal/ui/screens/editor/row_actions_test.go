package editor

import (
	"reflect"
	"testing"
)

func TestMoveItem(t *testing.T) {
	for _, c := range []struct {
		i, delta int
		want     []string
		moved    bool
	}{
		{4, -4, []string{"e", "a", "b", "c", "d"}, true},
		{0, 4, []string{"b", "c", "d", "e", "a"}, true},
		{2, -1, []string{"a", "c", "b", "d", "e"}, true},
		{2, 1, []string{"a", "b", "d", "c", "e"}, true},
		{0, -1, []string{"a", "b", "c", "d", "e"}, false},
		{4, 1, []string{"a", "b", "c", "d", "e"}, false},
	} {
		s := []string{"a", "b", "c", "d", "e"}
		if moved := moveItem(s, c.i, c.delta); moved != c.moved || !reflect.DeepEqual(s, c.want) {
			t.Errorf("moveItem(%d, %d) = %v %v, want %v %v", c.i, c.delta, s, moved, c.want, c.moved)
		}
	}
}
