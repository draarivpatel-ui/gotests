package genericreceiver

type Box[T any] struct{ value T }

type Pair[A ~int, B ~string] struct {
	first  A
	second B
}

type List[S ~[]E, E any] struct{ s S }
