package base

// A scope reads tracked values: it is declared again when one of them changes,
// and so are the scopes that hold it, down to the page's view.

// read records that the scope read core. A scope reads a value once a
// declaration however often its function asks for it.
func (entry *memoEntry) read(core *varCore) {
	for i := range entry.deps {
		if entry.deps[i].core == core {
			return
		}
	}
	entry.deps = append(entry.deps, varDep{core: core, index: int32(len(core.readers))})
	core.readers = append(core.readers, entry)
}

func (entry *memoEntry) unread(core *varCore) {
	for i := range entry.deps {
		if entry.deps[i].core == core {
			core.unsubscribe(entry, int(entry.deps[i].index))
			entry.deps = append(entry.deps[:i], entry.deps[i+1:]...)
			return
		}
	}
}

func (entry *memoEntry) moved(core *varCore, index int) {
	for i := range entry.deps {
		if entry.deps[i].core == core {
			entry.deps[i].index = int32(index)
			return
		}
	}
}

func (entry *memoEntry) varChanged() {
	entry.dirty, entry.readChanged = true, true
	if row, ok := entry.cell.(eachRow); ok {
		row.wake()
	}
	for parent := entry.parent; parent != nil; parent = parent.parent {
		parent.dirty = true
	}
	if entry.page != nil {
		// The page's view is a scope too: nothing it holds is declared again
		// until it is, and a page that holds nothing dirty replays itself.
		entry.page.rootScope.dirty = true
	}
}

// dropDeps ends what the scope's last declaration read: the next declaration
// reads what it reads, and nothing stays subscribed on behalf of a branch the
// scope no longer takes.
func (entry *memoEntry) dropDeps() {
	for _, dep := range entry.deps {
		dep.core.unsubscribe(entry, int(dep.index))
	}
	clear(entry.deps)
	entry.deps = entry.deps[:0]
	if entry.routes != nil {
		// A derived value whose reads are dropped has to run its function
		// again before its result is read: the next Get does.
		for _, slot := range entry.routes.deriveds {
			slot.dropDeps()
			slot.stale = slot.fn != nil
		}
	}
}
