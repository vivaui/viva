package base

// Child order is reconciled only when its declaration runs. Skipping a parent
// leaves the whole descendant lifetime tree untouched.
type memoList struct {
	first, last, next *memoEntry
}

func (list *memoList) begin() { list.next = list.first }

func (entry *memoEntry) unlink() {
	list := entry.list
	if list == nil {
		return
	}
	if entry.prev != nil {
		entry.prev.next = entry.next
	} else {
		list.first = entry.next
	}
	if entry.next != nil {
		entry.next.prev = entry.prev
	} else {
		list.last = entry.prev
	}
	if list.next == entry {
		list.next = entry.next
	}
	entry.list, entry.prev, entry.next = nil, nil, nil
}

func (list *memoList) keep(entry *memoEntry) {
	if list.next == entry && entry.list == list {
		list.next = entry.next
		return
	}
	entry.unlink()
	entry.list, entry.next = list, list.next
	if list.next != nil {
		entry.prev = list.next.prev
		list.next.prev = entry
	} else {
		entry.prev, list.last = list.last, entry
	}
	if entry.prev != nil {
		entry.prev.next = entry
	} else {
		list.first = entry
	}
}

func (list *memoList) finish(p *Page) {
	for list.next != nil {
		p.retireMemo(list.next)
	}
}

func (p *Page) retainMemo(entry *memoEntry) {
	p.identityWork.memos++
	if entry.scrollScope() != nil {
		p.retainScrollAncestors()
	}
	entry.identityOwner.parent = p.identityOwner()
	entry.visited = p.epoch
	if n := len(p.recording); n != 0 {
		entry.parent = p.recording[n-1]
		entry.parent.children.keep(entry)
	} else {
		entry.parent = nil
		p.memoRoots.keep(entry)
	}
}

func (p *Page) retireMemo(entry *memoEntry) {
	delete(p.checkFocus, entry)
	entry.dropDeps()
	if row, ok := entry.cell.(eachRow); ok {
		row.release(p) // an Each row gives its number among the keys back
	}
	entry.unlink()
	entry.children.begin()
	entry.children.finish(p)
	if entry.active {
		entry.active = false
		entry.lastAlive = p.epoch - 1
		p.queueIdentityOwner(&entry.identityOwner)
	}
	entry.retired = p.epoch
	p.expireIdentity(identityExpiry{kind: expireMemo, memo: entry, seen: p.epoch})
}
