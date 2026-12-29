package genericreceiver

type Node[T any] struct{ v T }

func (n *Node[V]) Get() V { return n.v }

func (n Node[V]) Copy() V { return n.v }

func (b Box[T]) Value() T { return b.value }

func (p Pair[X, Y]) FirstSecond(x X, y Y) (X, Y) { return x, y }

func (p Pair[B, A]) Swap() (A, B) { return p.second, p.first }

func (p Pair[_, Y]) Second(y Y) Y { return y }

func (p Pair[_, _]) Reset() bool { return true }

func (l *List[X, Y]) Set(s X, y Y) bool { l.s = s; return true }
