package base

import "testing"

func TestEachReservationPreservesDeclarations(t *testing.T) {
	for _, mode := range []string{"plain", "scroll", "lazy"} {
		t.Run(mode, func(t *testing.T) {
			p, c := identityPage()
			defer p.Close()
			items := make([]int, 1025)
			for i := range items {
				items[i] = i
			}
			keys, rows := 0, 0
			list := func() {
				Each(items, func(i int) int { keys++; return i }, func(i int) {
					rows++
					Row().Height(24).Children(func() {
						if i == 0 {
							for range 60 {
								Text("header")
							}
						}
						Text("item")
						Button("Open")
					})
				})
			}
			view := func() {
				if mode == "plain" {
					list()
					return
				}
				b := Scroll().Size(280, 180)
				if mode == "lazy" {
					b.Lazy()
				}
				b.Children(list)
			}
			paintIdentities(p, c, view)
			if keys != len(items) {
				t.Fatalf("first declaration called key %d times", keys)
			}
			if mode == "lazy" {
				if rows < 1 || rows >= len(items) || cap(p.View.Frame.Nodes) >= len(items) {
					t.Fatalf("lazy list grew to backing length: %d rows, %d nodes", rows, cap(p.View.Frame.Nodes))
				}
			} else if rows != len(items) {
				t.Fatalf("first declaration called row %d times", rows)
			}
			first := cap(p.View.Frame.Nodes)
			items = items[:1]
			paintIdentities(p, c, view)
			if mode != "lazy" && cap(p.View.Frame.Nodes) >= first {
				t.Fatal("large layout storage retained after shrinking")
			}
		})
	}
}

func TestEagerRowsReserveFromContents(t *testing.T) {
	for _, kind := range []string{"uniform", "empty", "header", "nested"} {
		t.Run(kind, func(t *testing.T) {
			p, c := identityPage()
			defer p.Close()
			items := make([]int, 2048)
			for i := range items {
				items[i] = i
			}
			keys, rows, children, early := 0, 0, 0, 0
			paintIdentities(p, c, func() {
				Scroll().Size(300, 200).Children(func() {
					Each(items, func(i int) int { keys++; return i }, func(i int) {
						rows++
						if i == 2 {
							early = cap(p.View.Frame.Nodes)
						}
						switch kind {
						case "header":
							if i == 0 {
								for range 120 {
									Text("header")
								}
							}
						case "uniform":
							Button("entry")
						case "nested":
							if i < 2 {
								Each(items[:3], func(j int) int { return j }, func(j int) { children++; Text("inner") })
							}
						}
					})
				})
			})
			if rows != len(items) || keys != len(items) {
				t.Fatalf("rows %d, keys %d", rows, keys)
			}
			switch kind {
			case "uniform":
				if early < len(p.View.Frame.Nodes) {
					t.Fatalf("uniform list grew from %d to fit %d nodes", early, len(p.View.Frame.Nodes))
				}
			case "header", "empty":
				if early > len(items)+len(items)/2 {
					t.Fatalf("oversized allocation %d for %d mostly empty rows", early, len(items))
				}
			case "nested":
				if children != 6 {
					t.Fatalf("ran %d nested declarations", children)
				}
			}
		})
	}
}
