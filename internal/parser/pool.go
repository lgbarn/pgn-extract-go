package parser

// pool creates values in groups, because one allocation for a group is much faster than one for
// each value. A group stays in memory as long as one of its values is in use.
type pool[T any] struct {
	size   int // Number of values in a group
	unused []T
}

// next returns a new value.
func (p *pool[T]) next() *T {
	return &p.nextList()[0]
}

// nextList returns a list with one new value.
func (p *pool[T]) nextList() []T {
	if len(p.unused) == 0 {
		p.unused = make([]T, p.size)
	}
	list := p.unused[:1:1]
	p.unused = p.unused[1:]
	return list
}

// startGroup puts the next value in a new group.
func (p *pool[T]) startGroup() {
	p.unused = nil
}
