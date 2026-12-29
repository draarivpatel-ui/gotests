package genericreceiver

import (
	"reflect"
	"testing"
)

func TestNode_Get(t *testing.T) {
	tests := []struct {
		name string
		n    *Node[int]
		want int
	}{
		// TODO: Add test cases.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := &Node[int]{}
			if got := n.Get(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Node[V].Get() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNode_Copy(t *testing.T) {
	tests := []struct {
		name string
		n    Node[int]
		want int
	}{
		// TODO: Add test cases.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := Node[int]{}
			if got := n.Copy(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Node[V].Copy() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBox_Value(t *testing.T) {
	tests := []struct {
		name string
		b    Box[int]
		want int
	}{
		// TODO: Add test cases.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := Box[int]{}
			if got := b.Value(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Box[T].Value() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPair_FirstSecond(t *testing.T) {
	type args struct {
		x int
		y string
	}
	tests := []struct {
		name  string
		p     Pair[int, string]
		args  args
		want  int
		want1 string
	}{
		// TODO: Add test cases.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Pair[int, string]{}
			got, got1 := p.FirstSecond(tt.args.x, tt.args.y)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Pair[X, Y].FirstSecond() got = %v, want %v", got, tt.want)
			}
			if !reflect.DeepEqual(got1, tt.want1) {
				t.Errorf("Pair[X, Y].FirstSecond() got1 = %v, want %v", got1, tt.want1)
			}
		})
	}
}

func TestPair_Swap(t *testing.T) {
	tests := []struct {
		name  string
		p     Pair[int, string]
		want  string
		want1 int
	}{
		// TODO: Add test cases.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Pair[int, string]{}
			got, got1 := p.Swap()
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Pair[B, A].Swap() got = %v, want %v", got, tt.want)
			}
			if !reflect.DeepEqual(got1, tt.want1) {
				t.Errorf("Pair[B, A].Swap() got1 = %v, want %v", got1, tt.want1)
			}
		})
	}
}

func TestPair_Second(t *testing.T) {
	type args struct {
		y string
	}
	tests := []struct {
		name string
		p    Pair[int, string]
		args args
		want string
	}{
		// TODO: Add test cases.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Pair[int, string]{}
			if got := p.Second(tt.args.y); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Pair[A, Y].Second() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPair_Reset(t *testing.T) {
	tests := []struct {
		name string
		p    Pair[int, string]
		want bool
	}{
		// TODO: Add test cases.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Pair[int, string]{}
			if got := p.Reset(); got != tt.want {
				t.Errorf("Pair[A, B].Reset() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestList_Set(t *testing.T) {
	type args struct {
		s []int
		y int
	}
	tests := []struct {
		name string
		l    *List[[]int, int]
		args args
		want bool
	}{
		// TODO: Add test cases.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := &List[[]int, int]{}
			if got := l.Set(tt.args.s, tt.args.y); got != tt.want {
				t.Errorf("List[X, Y].Set() = %v, want %v", got, tt.want)
			}
		})
	}
}
