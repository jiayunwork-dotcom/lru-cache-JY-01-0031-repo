// Package list implements a minimal intrusive-free doubly linked list.
//
// The list is ordered from most-recently-used (Front) to least-recently-used
// (Back). It stores values of any type via the Node.Value field and exposes the
// raw nodes to callers, which lets an owner map a key to its node and move that
// same node to the front on access without reallocating.
package list

// Node is a single element of the list.
type Node struct {
	Value any
	Prev  *Node
	Next  *Node
}

// List is a doubly linked list. head is the front (most-recent) and tail is the
// back (least-recent). It has no sentinel node.
type List struct {
	head *Node
	tail *Node
	len  int
}

// New returns an empty list.
func New() *List {
	return &List{}
}

// Len returns the number of elements in the list.
func (l *List) Len() int {
	return l.len
}

// Front returns the most-recently-used node, or nil if the list is empty.
func (l *List) Front() *Node {
	return l.head
}

// Back returns the least-recently-used node, or nil if the list is empty.
func (l *List) Back() *Node {
	return l.tail
}

// PushFront inserts v at the front of the list and returns its node.
func (l *List) PushFront(v any) *Node {
	n := &Node{Value: v}
	l.pushFrontNode(n)
	return n
}

// pushFrontNode links an existing node n at the front without allocating.
func (l *List) pushFrontNode(n *Node) {
	n.Prev = nil
	n.Next = l.head
	if l.head != nil {
		l.head.Prev = n
	}
	l.head = n
	if l.tail == nil {
		l.tail = n
	}
	l.len++
}

// Remove unlinks n from the list. It is a no-op when n is nil.
func (l *List) Remove(n *Node) {
	if n == nil {
		return
	}
	if n.Prev != nil {
		n.Prev.Next = n.Next
	} else if l.head == n {
		l.head = n.Next
	}
	if n.Next != nil {
		n.Next.Prev = n.Prev
	} else if l.tail == n {
		l.tail = n.Prev
	}
	n.Prev = nil
	n.Next = nil
	l.len--
}

// MoveToFront moves an existing node n to the front (most-recent position).
// It is a no-op when n is nil or already at the front.
func (l *List) MoveToFront(n *Node) {
	if n == nil || l.head == n {
		return
	}
	l.Remove(n)
	l.pushFrontNode(n)
}
