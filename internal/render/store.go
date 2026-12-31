package render

import (
	"fmt"
	"slices"

	"github.com/vivaui/viva/internal/scene"
)

// Rectangle is one flattened rectangle instance in deterministic paint order.
type Rectangle struct {
	ID     scene.ID
	Kind   scene.Kind
	Bounds scene.Rect
	Color  scene.Color
	Radius float32
	Points [3]scene.Point
	Layer  uint16
	// EdgeMask selects the triangle edges that receive boundary feathering.
	// scene.StrokeQuadEdgeMask also enables coverage from the opposite edge.
	EdgeMask          uint8
	hasStrokeCoverage bool
	// Shade, when On, gives the triangle the colors of its second and third
	// corner; Color is the first's. Flat clipped strokes reuse the same
	// slots for coverage coordinates, keeping the instance pointer-free.
	Shade scene.Shade
	// Shadow places and blurs a KindShadow instance: Bounds and Radius are the
	// rectangle that casts it.
	Shadow scene.Shadow
	// Clipped reports that the instance is drawn only inside Clip, a region of
	// the window in logical pixels that cuts it. An instance wholly inside its
	// canvas clip is not Clipped. Like Layer, the field is not part of the
	// scene: the application layer stamps it on the instance after Apply.
	Clipped bool
	Clip    scene.Rect
}

// SetStrokeCoverage stores a flat clipped stroke's original feathering edges.
func (rectangle *Rectangle) SetStrokeCoverage(coverage scene.StrokeCoverage) {
	a, b, c := coverage.Points[0], coverage.Points[1], coverage.Points[2]
	rectangle.hasStrokeCoverage = true
	rectangle.Shade.Colors = [2]scene.Color{
		{Red: a.X, Green: a.Y, Blue: b.X, Alpha: b.Y},
		{Red: c.X, Green: c.Y, Blue: float32(coverage.EdgeMask)},
	}
}

// StrokeCoverage returns the original feathering edges of a flat clipped stroke.
func (rectangle Rectangle) StrokeCoverage() (scene.StrokeCoverage, bool) {
	if !rectangle.hasStrokeCoverage {
		return scene.StrokeCoverage{}, false
	}
	ab, c := rectangle.Shade.Colors[0], rectangle.Shade.Colors[1]
	return scene.StrokeCoverage{
		Points:   [3]scene.Point{{X: ab.Red, Y: ab.Green}, {X: ab.Blue, Y: ab.Alpha}, {X: c.Red, Y: c.Green}},
		EdgeMask: uint8(c.Blue),
	}, true
}

// VertexColors is the color at each corner of a triangle: all Color for a flat
// one, so a renderer that interpolates colors across the face needs no special
// case for either.
func (rectangle Rectangle) VertexColors() [3]scene.Color {
	if !rectangle.Shade.On {
		return [3]scene.Color{rectangle.Color, rectangle.Color, rectangle.Color}
	}
	return [3]scene.Color{rectangle.Color, rectangle.Shade.Colors[0], rectangle.Shade.Colors[1]}
}

// Update describes the smallest contiguous rectangle range changed by Apply.
// Count may extend past the previous instance count when shapes were appended
// or inserted: a backend must grow its retained storage for that suffix rather
// than reject the count change. Shrink reports that the new total is smaller
// and the backend must truncate its retained storage to len(rectangles) after
// applying the suffix. Rebuild remains the fallback when the change cannot be
// expressed as a suffix.
type Update struct {
	First   int
	Count   int
	Rebuild bool
	Shrink  bool
}

// Empty reports whether an update requires no renderer work.
func (update Update) Empty() bool {
	return update.Count == 0 && !update.Rebuild && !update.Shrink
}

// node is one node of the retained tree. The geometry of a shape lives only in
// the flattened rectangles, reached through instanceBySlot; the node carries
// just the links and kind the tree needs. A node inserted by the current batch
// has no instance yet and is marked by a freshInstance-encoded slot, resolved
// from the batch's changes when the batch falls back to a rebuild.
type node struct {
	id       scene.ID
	parent   scene.ID
	first    scene.ID
	last     scene.ID
	previous scene.ID
	next     scene.ID
	kind     scene.Kind
	alive    bool
}

// Store retains renderer-owned nodes and a flat rectangle instance list.
// freshInstance marks an instanceBySlot entry that names a change in the batch
// being applied rather than a rectangle in the store: the node was inserted by
// this batch and has no instance until the batch finishes flattening it.
const freshInstance = uint32(1) << 31

// unlinked marks, while a batch links its new nodes, the slot of a new node not
// linked yet; the rest of the entry is the index of its change in the batch.
const unlinked = uint32(1) << 30

type Store struct {
	nodes          []node
	instanceBySlot []uint32
	rectangles     []Rectangle
	// order is the paint order one rebuild computes for the new batch; scratch
	// is the walk stack. Both are reused from batch to batch; releaseScratch
	// gives back what a past large batch left in them.
	order   []scene.ID
	scratch []scene.ID
	// deleted collects the instances a batch removes, and linking is the walk
	// stack of the new nodes a batch links; both are reused like order.
	deleted  []int
	linking  []int
	inserted []uint32
	root     scene.ID
}

// releaseScratch gives back the batch scratch a page that just shrank no longer
// needs, so a one-off peak does not stay for the rest of the session. The
// scratch holds nothing between batches and only ever looks oversized after
// the page shrinks, so this runs then and costs other frames nothing; a page
// that stays large keeps what its batches use and never reallocates.
func (store *Store) releaseScratch() {
	page := len(store.rectangles)
	if oversized(cap(store.order), page) {
		store.order = make([]scene.ID, 0, max(page, minScratch))
	}
	if oversized(cap(store.scratch), page) {
		store.scratch = make([]scene.ID, 0, max(page, minScratch))
	}
	if oversized(cap(store.deleted), page) {
		store.deleted = make([]int, 0, max(page, minScratch))
	}
	if oversized(cap(store.inserted), page) {
		store.inserted = nil
	}
	if oversized(cap(store.linking), page) {
		store.linking = make([]int, 0, max(page, minScratch))
	}
}

// minScratch is the capacity batch scratch is given back at; trimAt is the
// capacity below which it is never released.
const minScratch, trimAt = 64, 4096

// oversized is the retention rule for batch scratch: past trimAt, it keeps at
// most four times the page it serves.
func oversized(capacity, page int) bool {
	return capacity > trimAt && page*4 < capacity
}

// Rectangles returns the current ordered rectangle instances. The result is
// invalidated by the next call to Apply.
func (store *Store) Rectangles() []Rectangle {
	return store.rectangles
}

// Apply consumes incremental scene changes and updates retained render state.
func (store *Store) Apply(changes []scene.Change) (Update, error) {
	if len(changes) == 0 {
		return Update{}, nil
	}

	if changesAreDeletes(changes) {
		return store.deleteBatch(changes)
	}

	structureChanged := false
	// shrunk is the first instance a delete in the batch removed; the update
	// then runs from there to the end of the list, as a delete-only batch's.
	shrunk := -1
	before := len(store.rectangles)
	// Keep only indices in dependency order. The append, splice and
	// rebuild paths all read geometry from the original change batch.
	inserted := store.inserted[:0]
	rootShapes := true
	var largestSlot uint32

	// Deletes are applied before upserts. The scene relinks a deleted node's
	// successor without reporting that successor, so an upsert of it (queued
	// earlier in the same batch for another reason, such as a new color) carries
	// the post-delete previous sibling. Applied in queue order it would see the
	// stale link and be rejected as a structural mutation, dropping the rest of
	// the batch. The deleted instances leave the list before anything is
	// inserted, so every index below is one in the list the batch ends with.
	store.deleted = store.deleted[:0]
	for _, change := range changes {
		switch change.Operation {
		case scene.OperationDelete:
			if err := store.removeInstance(change.ID); err != nil {
				return Update{}, err
			}
			structureChanged = true
		case scene.OperationUpsert:
			if slot, ok := change.ID.Slot(); ok {
				largestSlot = max(largestSlot, slot)
			}
		default:
			return Update{}, fmt.Errorf("render: unsupported operation %d", change.Operation)
		}
	}
	if len(store.deleted) > 0 {
		shrunk = store.compact()
	}
	store.ensureSlots(largestSlot)
	oldCount := len(store.rectangles)
	appendOnly := oldCount > 0

	// New nodes are linked before changed ones are applied. The scene reports a
	// node's current neighbours, so an existing node's upsert queued before the
	// insert of its new predecessor already names that predecessor, which the
	// store only learns of when it reaches the insert. A new node can likewise
	// name a parent or previous sibling that is new too and queued after it (a
	// shape inserted between a new one and its predecessor), so every new node
	// is marked first and each is linked after the new nodes it names. Parents
	// and previous siblings form a tree and lists, so the walk ends; a batch
	// that names a cycle is rejected.
	fresh, freshShapes := 0, 0
	for index, change := range changes {
		if change.Operation != scene.OperationUpsert || store.exists(change.ID) {
			continue
		}
		slot, ok := change.ID.Slot()
		if !ok {
			return Update{}, fmt.Errorf("render: invalid node ID %d", change.ID)
		}
		store.instanceBySlot[slot] = unlinked | uint32(index)
		fresh++
		if change.Kind != scene.KindGroup {
			freshShapes++
		}
	}
	inserted = slices.Grow(inserted, freshShapes)
	store.inserted = inserted
	for index := 0; fresh > 0 && index < len(changes); index++ {
		if store.unlinkedChange(changes, changes[index].ID) < 0 {
			continue
		}
		stack := append(store.linking[:0], index)
		for len(stack) > 0 {
			if len(stack) > len(changes) {
				return Update{}, fmt.Errorf("render: node %d is placed after or inside itself", changes[stack[0]].ID)
			}
			top := stack[len(stack)-1]
			change := changes[top]
			if dependency := store.unlinkedChange(changes, change.Parent); dependency >= 0 {
				stack = append(stack, dependency)
				continue
			}
			if dependency := store.unlinkedChange(changes, change.PreviousSibling); dependency >= 0 {
				stack = append(stack, dependency)
				continue
			}
			stack = stack[:len(stack)-1]
			if store.unlinkedChange(changes, change.ID) < 0 {
				continue // linked already, as the dependency of another
			}
			if _, _, err := store.upsert(change); err != nil {
				return Update{}, err
			}
			fresh--
			slot, _ := change.ID.Slot()
			store.instanceBySlot[slot] = 0
			if change.Kind != scene.KindGroup {
				store.instanceBySlot[slot] = freshInstance | uint32(len(inserted))
				inserted = append(inserted, uint32(top))
			}
			structureChanged = true
			if change.Kind == scene.KindGroup || change.Parent != store.root {
				appendOnly = false
			}
			if change.Kind != scene.KindGroup && change.Parent != store.root {
				rootShapes = false
			}
		}
		store.linking = stack
	}

	first := oldCount
	last := -1
	for _, change := range changes {
		if change.Operation != scene.OperationUpsert {
			continue
		}
		_, instance, err := store.upsert(change)
		if err != nil {
			return Update{}, err
		}
		if instance >= 0 {
			if instance < first {
				first = instance
			}
			if instance > last {
				last = instance
			}
		}
	}

	if structureChanged {
		store.rectangles = scene.GrowShapes(store.rectangles, len(inserted))
		// The common structural change is an overlay or a row appended after
		// everything already on screen. The scene inserts shapes directly under
		// its root, so a chain of new shapes whose previous sibling is the old
		// last instance is exactly a suffix of paint order.
		if appendOnly && len(inserted) > 0 {
			previous := store.rectangles[oldCount-1].ID
			for _, index := range inserted {
				change := changes[index]
				if change.PreviousSibling != previous {
					appendOnly = false
					break
				}
				previous = change.ID
			}
		}
		switch {
		case appendOnly && len(inserted) > 0:
			for _, index := range inserted {
				change := changes[index]
				slot, _ := change.ID.Slot()
				store.instanceBySlot[slot] = uint32(len(store.rectangles) + 1)
				store.rectangles = append(store.rectangles, rectangleOf(change))
			}
			if last < oldCount+len(inserted)-1 {
				last = oldCount + len(inserted) - 1
			}
			if first > oldCount {
				first = oldCount
			}
		case rootShapes && len(inserted) > 0 && oldCount > 0:
			// Linking puts each new shape after its dependencies. A chain of
			// root siblings in that order needs only one gap and one reindex.
			// Resolve the next run against the updated slots: its anchor may
			// have moved or been inserted by an earlier run.
			pending := inserted
			for len(pending) > 0 {
				at := 0
				if previous := changes[pending[0]].PreviousSibling; previous != 0 {
					slot, _ := previous.Slot()
					instance := store.instanceIndex(slot, previous)
					if instance < 0 {
						if err := store.rebuild(changes, inserted); err != nil {
							return Update{}, err
						}
						return Update{Count: len(store.rectangles), Rebuild: true}, nil
					}
					at = instance + 1
				}
				run := 1
				for run < len(pending) && changes[pending[run]].PreviousSibling == changes[pending[run-1]].ID {
					run++
				}
				end := len(store.rectangles)
				store.rectangles = store.rectangles[:end+run]
				copy(store.rectangles[at+run:], store.rectangles[at:end])
				for offset, index := range pending[:run] {
					store.rectangles[at+offset] = rectangleOf(changes[index])
				}
				store.reindexFrom(at)
				first = min(first, at)
				pending = pending[run:]
			}
			if last < len(store.rectangles)-1 {
				last = len(store.rectangles) - 1
			}
		case len(inserted) == 0 && shrunk >= 0:
			// Only deletes, alongside changes to shapes that stay.
		default:
			if err := store.rebuild(changes, inserted); err != nil {
				return Update{}, err
			}
			return Update{Count: len(store.rectangles), Rebuild: true}, nil
		}
	}
	if shrunk >= 0 {
		// Everything after the first removed instance moved: send it all, and
		// let a backend truncate when the list ended shorter than it began.
		first = min(first, shrunk)
		return Update{First: first, Count: len(store.rectangles) - first, Shrink: len(store.rectangles) < before}, nil
	}
	if last < first {
		return Update{}, nil
	}
	return Update{First: first, Count: last - first + 1}, nil
}

// changesAreDeletes reports whether a batch only removes nodes. Deletions are
// the common structural change that can be expressed as a suffix update: the
// retained rectangles compact in place, and the backend only needs to truncate
// its store after copying the moved suffix.
func changesAreDeletes(changes []scene.Change) bool {
	for _, change := range changes {
		if change.Operation != scene.OperationDelete {
			return false
		}
	}
	return true
}

func (store *Store) deleteBatch(changes []scene.Change) (Update, error) {
	store.deleted = store.deleted[:0]
	for _, change := range changes {
		if err := store.removeInstance(change.ID); err != nil {
			return Update{}, err
		}
	}
	if len(store.deleted) == 0 {
		return Update{}, nil
	}
	first := store.compact()
	return Update{First: first, Count: len(store.rectangles) - first, Shrink: true}, nil
}

// removeInstance removes node id and notes its instance, if it has one, in
// deleted for compact.
func (store *Store) removeInstance(id scene.ID) error {
	slot, ok := id.Slot()
	if !ok || int(slot) >= len(store.nodes) {
		return fmt.Errorf("render: delete references invalid node %d", id)
	}
	if instance := store.instanceIndex(slot, id); instance >= 0 {
		store.deleted = append(store.deleted, instance)
	}
	return store.remove(id)
}

// compact drops the instances in deleted from the list in one pass, renumbers
// the slots after the first of them, and returns it.
func (store *Store) compact() int {
	slices.Sort(store.deleted)
	first := store.deleted[0]
	write, next := first, 0
	for read := first; read < len(store.rectangles); read++ {
		if next < len(store.deleted) && store.deleted[next] == read {
			next++
			continue
		}
		store.rectangles[write] = store.rectangles[read]
		write++
	}
	store.rectangles = store.rectangles[:write]
	store.reindexFrom(first)
	store.releaseScratch()
	return first
}

// rectangleOf is the render instance a scene change describes.
func rectangleOf(change scene.Change) Rectangle {
	var shape scene.Shape
	if change.Shape != nil {
		shape = *change.Shape
	}
	rectangle := Rectangle{
		ID:       change.ID,
		Kind:     change.Kind,
		Bounds:   change.Bounds,
		Color:    change.Color,
		Radius:   change.Radius,
		Points:   shape.Points,
		EdgeMask: change.EdgeMask,
		Shade:    shape.Shade,
		Shadow:   shape.Shadow,
	}
	if shape.Coverage != nil {
		rectangle.SetStrokeCoverage(*shape.Coverage)
	}
	return rectangle
}

// reindexFrom repoints every slot whose instance is at or after index,
// after an insertion shifted the tail of the instance list.
func (store *Store) reindexFrom(index int) {
	for position := index; position < len(store.rectangles); position++ {
		if slot, ok := store.rectangles[position].ID.Slot(); ok {
			store.instanceBySlot[slot] = uint32(position + 1)
		}
	}
}

// unlinkedChange is the index in changes of the new node id when the batch has
// not linked it yet, or -1.
func (store *Store) unlinkedChange(changes []scene.Change, id scene.ID) int {
	slot, ok := id.Slot()
	if !ok || int(slot) >= len(store.nodes) || store.nodes[slot].alive {
		return -1
	}
	encoded := store.instanceBySlot[slot]
	if encoded&unlinked == 0 || encoded&freshInstance != 0 {
		return -1
	}
	index := int(encoded &^ unlinked)
	if index >= len(changes) || changes[index].ID != id {
		return -1
	}
	return index
}

// exists reports whether the store already holds the node with this identity.
func (store *Store) exists(id scene.ID) bool {
	slot, ok := id.Slot()
	return ok && int(slot) < len(store.nodes) && store.nodes[slot].alive && store.nodes[slot].id == id
}

func (store *Store) upsert(change scene.Change) (bool, int, error) {
	slot, ok := change.ID.Slot()
	if !ok {
		return false, -1, fmt.Errorf("render: invalid node ID %d", change.ID)
	}
	store.ensureSlots(slot)
	current := &store.nodes[slot]
	if current.alive {
		if current.id != change.ID {
			return false, -1, fmt.Errorf("render: slot %d still owns node %d", slot, current.id)
		}
		// A shape may turn from a rectangle into a triangle or a shadow and back without
		// moving: it keeps its place in paint order. Anything else about its
		// place in the tree is structural.
		if current.parent != change.Parent || current.previous != change.PreviousSibling || (current.kind != change.Kind && (current.kind == scene.KindGroup || change.Kind == scene.KindGroup)) {
			return false, -1, fmt.Errorf("render: structural mutation requires delete and insert for node %d", change.ID)
		}
		current.kind = change.Kind
		instance := store.instanceIndex(slot, change.ID)
		if instance >= 0 {
			// Update the drawn geometry in place, leaving Layer, Clipped and
			// Clip for the application layer to stamp.
			rectangle := &store.rectangles[instance]
			rectangle.Kind = change.Kind
			rectangle.Bounds = change.Bounds
			rectangle.Color = change.Color
			rectangle.Radius = change.Radius
			rectangle.hasStrokeCoverage = false
			if change.Shape != nil {
				rectangle.Points = change.Shape.Points
				rectangle.Shade = change.Shape.Shade
				rectangle.Shadow = change.Shape.Shadow
				if change.Shape.Coverage != nil {
					rectangle.SetStrokeCoverage(*change.Shape.Coverage)
				}
			}
			rectangle.EdgeMask = change.EdgeMask
		}
		return false, instance, nil
	}

	current.id = change.ID
	current.parent = change.Parent
	current.previous = change.PreviousSibling
	current.kind = change.Kind
	current.alive = true

	if change.Parent == 0 {
		if store.root != 0 && store.root != change.ID {
			return false, -1, fmt.Errorf("render: multiple roots %d and %d", store.root, change.ID)
		}
		store.root = change.ID
		return true, -1, nil
	}

	parent, err := store.live(change.Parent)
	if err != nil {
		return false, -1, fmt.Errorf("render: parent for node %d: %w", change.ID, err)
	}
	if parent.kind != scene.KindGroup {
		return false, -1, fmt.Errorf("render: parent %d is not a group", change.Parent)
	}

	if change.PreviousSibling == 0 {
		current.next = parent.first
		if parent.first != 0 {
			next, err := store.live(parent.first)
			if err != nil {
				return false, -1, err
			}
			next.previous = change.ID
		} else {
			parent.last = change.ID
		}
		parent.first = change.ID
	} else {
		previous, err := store.live(change.PreviousSibling)
		if err != nil {
			return false, -1, fmt.Errorf("render: previous sibling for node %d: %w", change.ID, err)
		}
		if previous.parent != change.Parent {
			return false, -1, fmt.Errorf("render: previous sibling %d has a different parent", change.PreviousSibling)
		}
		current.next = previous.next
		previous.next = change.ID
		if current.next != 0 {
			next, err := store.live(current.next)
			if err != nil {
				return false, -1, err
			}
			next.previous = change.ID
		} else {
			parent.last = change.ID
		}
	}

	return true, -1, nil
}

func (store *Store) remove(id scene.ID) error {
	slot, ok := id.Slot()
	if !ok || int(slot) >= len(store.nodes) {
		return fmt.Errorf("render: delete references invalid node %d", id)
	}
	current := &store.nodes[slot]
	if !current.alive || current.id != id {
		return fmt.Errorf("render: delete references stale node %d", id)
	}

	if current.parent == 0 {
		if store.root == id {
			store.root = 0
		}
	} else {
		parent, err := store.live(current.parent)
		if err != nil {
			return err
		}
		if current.previous == 0 {
			parent.first = current.next
		} else {
			previous, err := store.live(current.previous)
			if err != nil {
				return err
			}
			previous.next = current.next
		}
		if current.next == 0 {
			parent.last = current.previous
		} else {
			next, err := store.live(current.next)
			if err != nil {
				return err
			}
			next.previous = current.previous
		}
	}

	*current = node{}
	store.instanceBySlot[slot] = 0
	return nil
}

// rebuild re-flattens the instance list after a structural change the
// incremental paths cannot express: a batch mixing deletes with upserts, a
// shape inserted somewhere other than the root's tail, or an insertion whose
// previous sibling has no instance.
//
// Geometry lives only in the flattened rectangles. A live shape reaches its
// rectangle through instanceBySlot; a shape this batch inserted carries the
// freshInstance marker and is taken from changes instead. Deletions compact the
// list in place. Insertions first compute the new paint order from the retained
// tree, then rewrite the list from the back: an existing instance only ever
// moves to a later position, so a descending write cannot overwrite an instance
// it has not read yet.
func (store *Store) rebuild(changes []scene.Change, inserted []uint32) error {
	kept := store.rectangles[:0]
	for _, rectangle := range store.rectangles {
		slot, ok := rectangle.ID.Slot()
		if !ok {
			continue
		}
		current := &store.nodes[slot]
		if current.alive && current.id == rectangle.ID {
			kept = append(kept, rectangle)
			store.instanceBySlot[slot] = uint32(len(kept))
		}
	}
	store.rectangles = kept
	if len(inserted) == 0 {
		return nil
	}
	if store.root == 0 {
		return fmt.Errorf("render: inserted shapes without a root")
	}

	// A batch that deleted something and then appended at the root's tail is
	// still an append once the deletions are compacted, which is the common
	// shape of a delete: skip the walk and the descending rewrite entirely.
	last := scene.ID(0)
	if count := len(store.rectangles); count > 0 {
		last = store.rectangles[count-1].ID
	}
	tail := true
	for _, index := range inserted {
		change := changes[index]
		if change.Parent != store.root || change.PreviousSibling != last {
			tail = false
			break
		}
		last = change.ID
	}
	if tail {
		for _, index := range inserted {
			change := changes[index]
			slot, _ := change.ID.Slot()
			store.instanceBySlot[slot] = uint32(len(store.rectangles) + 1)
			store.rectangles = append(store.rectangles, rectangleOf(change))
		}
		return nil
	}

	store.order = store.order[:0]
	store.scratch = store.scratch[:0]
	store.scratch = append(store.scratch, store.root)
	for len(store.scratch) > 0 {
		last := len(store.scratch) - 1
		id := store.scratch[last]
		store.scratch = store.scratch[:last]
		current, err := store.live(id)
		if err != nil {
			return err
		}
		if current.kind == scene.KindRectangle || current.kind == scene.KindTriangle || current.kind == scene.KindShadow {
			store.order = append(store.order, id)
		}
		for child := current.last; child != 0; {
			store.scratch = append(store.scratch, child)
			childNode, err := store.live(child)
			if err != nil {
				return err
			}
			child = childNode.previous
		}
	}

	count := len(store.order)
	if count < len(store.rectangles) {
		store.rectangles = store.rectangles[:count]
	}
	for len(store.rectangles) < count {
		store.rectangles = append(store.rectangles, Rectangle{})
	}
	for position := count - 1; position >= 0; position-- {
		id := store.order[position]
		slot, _ := id.Slot()
		rectangle, err := store.rectangleFor(slot, id, changes, inserted)
		if err != nil {
			return err
		}
		store.rectangles[position] = rectangle
		store.instanceBySlot[slot] = uint32(position + 1)
	}
	store.rectangles = store.rectangles[:count]
	return nil
}

// rectangleFor is the geometry of one shape during a rebuild: the instance the
// store already held, or the batch change that inserted it.
func (store *Store) rectangleFor(slot uint32, id scene.ID, changes []scene.Change, inserted []uint32) (Rectangle, error) {
	encoded := store.instanceBySlot[slot]
	if encoded&freshInstance != 0 {
		index := encoded &^ freshInstance
		if int(index) >= len(inserted) {
			return Rectangle{}, fmt.Errorf("render: shape %d has no insert record", id)
		}
		return rectangleOf(changes[inserted[index]]), nil
	}
	if index := int(encoded - 1); index >= 0 && index < len(store.rectangles) && store.rectangles[index].ID == id {
		return store.rectangles[index], nil
	}
	return Rectangle{}, fmt.Errorf("render: shape %d lost its geometry", id)
}

func (store *Store) ensureSlots(slot uint32) {
	required := int(slot) + 1
	if required <= len(store.nodes) {
		return
	}
	store.nodes = scene.GrowShapes(store.nodes, required-len(store.nodes))[:required]
	store.instanceBySlot = append(store.instanceBySlot, make([]uint32, required-len(store.instanceBySlot))...)
}

func (store *Store) live(id scene.ID) (*node, error) {
	slot, ok := id.Slot()
	if !ok || int(slot) >= len(store.nodes) {
		return nil, fmt.Errorf("node %d has no render slot", id)
	}
	current := &store.nodes[slot]
	if !current.alive || current.id != id {
		return nil, fmt.Errorf("node %d is not live", id)
	}
	return current, nil
}

func (store *Store) instanceIndex(slot uint32, id scene.ID) int {
	encoded := store.instanceBySlot[slot]
	if encoded == 0 {
		return -1
	}
	index := int(encoded - 1)
	if index >= len(store.rectangles) || store.rectangles[index].ID != id {
		return -1
	}
	return index
}
