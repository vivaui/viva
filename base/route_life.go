package base

// routeLife belongs to the declaration that registers an input route.
type routeLife struct {
	owner    *identityOwner
	page     *Page
	declared uint32
}

// declare makes the current scope the route's owner. It reports whether the
// route changed owner and whether this is its first declaration in this paint.
//
// A scope counts a route once, at its first declaration in a paint: that is what
// lets a scope whose records were all declared skip reconciling them. A route
// that comes back to a scope it left earlier in the same paint is in that
// scope's list twice and counted once, so that scope reconciles.
func (life *routeLife) declare(p *Page) (moved, fresh bool) {
	owner := p.identityOwner()
	moved, fresh = life.owner != owner || life.page != p, life.declared != p.epoch
	if moved {
		if life.owner != nil {
			invalidateIdentityOwner(life.owner)
			life.page.queueIdentityOwner(life.owner)
		}
		life.owner, life.page = owner, p
	}
	if fresh {
		owner.touched++
	}
	life.declared = p.epoch
	return
}
