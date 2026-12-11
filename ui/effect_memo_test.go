package ui_test

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vivaui/viva/ui"
)

func TestMemoEffectCompletionReentersItsConsumer(t *testing.T) {
	release := make(chan struct{})
	var releaseOnce sync.Once
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })
	state := ui.NewEffect[string, int](func(context.Context) (string, error) {
		<-release
		return "loaded", nil
	})
	value, took, runs := "pending", 0, 0
	view := func() {
		ui.Memo(func() {
			runs++
			ui.Effect(state, 1)
			ui.Text(value)
			if result, _, ok := state.Take(); ok {
				value = result
				took++
			}
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	for range 4 {
		mp.draw(view)
	}
	if runs != 1 {
		t.Fatal("an in-flight effect forced repeated declarations")
	}
	releaseOnce.Do(func() { close(release) })
	waitEffect(t, func() { mp.draw(view) }, func() bool { return took == 1 })
	mp.draw(view)
	if !strings.Contains(textsOf(mp.Surface), "loaded") {
		t.Fatal("consuming a result after the text was declared left stale output")
	}
	before := runs
	for range 4 {
		mp.draw(view)
	}
	if runs != before || took != 1 {
		t.Fatal("a consumed result repeatedly invalidated or was taken again")
	}
}

func TestMemoEffectSharedOwnersCancelOnlyAfterTheLastUnmount(t *testing.T) {
	var starts, stopped atomic.Int32
	state := ui.NewEffect[int, int](func(ctx context.Context) (int, error) {
		starts.Add(1)
		<-ctx.Done()
		stopped.Add(1)
		return 0, ctx.Err()
	})
	first, second, runs := true, true, 0
	view := func() {
		if first {
			ui.Key("first")
			ui.Memo(func() {
				runs++
				ui.Effect(state, 1)
			})
		}
		if second {
			ui.Key("second")
			ui.Memo(func() {
				runs++
				ui.Effect(state, 1)
			})
		}
	}
	mp := newMemoPage()
	defer mp.page.Close()
	draw := func() { mp.draw(view) }
	waitEffect(t, draw, func() bool { return starts.Load() == 1 })
	first = false
	for range 5 {
		draw()
	}
	if starts.Load() != 1 || stopped.Load() != 0 || runs != 2 || len(mp.page.GetEffects()) != 1 {
		t.Fatal("removing one cached consumer cancelled or restarted shared work")
	}
	second = false
	waitEffect(t, draw, func() bool { return stopped.Load() == 1 })
	if len(mp.page.GetEffects()) != 0 {
		t.Fatal("the last removed consumer left work registered")
	}
}

func TestEffectKeepsCompletedContextUntilKeyReplacementOrUnmount(t *testing.T) {
	contexts := make(chan context.Context, 4)
	state := ui.NewEffectKeyed[int, int](func(ctx context.Context, key int) (int, error) {
		contexts <- ctx
		return key, nil
	})
	key, took := 1, 0
	view := func() {
		ui.MemoOn(key, func() {
			ui.Effect(state, key)
			if _, _, ok := state.Take(); ok {
				took++
			}
		})
	}
	mp := newMemoPage()
	draw := func() { mp.draw(view) }
	waitEffect(t, draw, func() bool { return took == 1 })
	first := <-contexts
	select {
	case <-first.Done():
		t.Fatal("completion cancelled the current key's lifetime")
	default:
	}
	key = 2
	draw()
	select {
	case <-first.Done():
	default:
		t.Fatal("replacing a completed key lost its cancellation handle")
	}
	waitEffect(t, draw, func() bool { return took == 2 })
	second := <-contexts
	mp.page.Close()
	select {
	case <-second.Done():
	default:
		t.Fatal("closing a completed effect lost its context")
	}
}

func TestMemoSequentialEffectDoesNotStartPendingWorkAfterUnmount(t *testing.T) {
	release := make(chan struct{})
	var releaseOnce sync.Once
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })
	returned, next := make(chan struct{}), make(chan int, 1)
	var starts atomic.Int32
	state := ui.NewEffectKeyed[int, int](func(ctx context.Context, key int) (int, error) {
		starts.Add(1)
		if key == 1 {
			<-release
			close(returned)
		} else {
			next <- key
		}
		return key, nil
	}).Sequential()
	key, show := 1, true
	view := func() {
		if show {
			ui.MemoOn(key, func() { ui.Effect(state, key) })
		}
	}
	mp := newMemoPage()
	defer mp.page.Close()
	draw := func() { mp.draw(view) }
	waitEffect(t, draw, func() bool { return starts.Load() == 1 })
	key = 2
	for range 4 {
		draw()
	}
	if starts.Load() != 1 {
		t.Fatal("Sequential started before the cancelled run returned")
	}
	show = false
	draw()
	releaseOnce.Do(func() { close(release) })
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("the cancelled run did not return")
	}
	select {
	case key := <-next:
		t.Fatalf("an unmounted effect started queued key %d", key)
	case <-time.After(100 * time.Millisecond):
	}
	if starts.Load() != 1 {
		t.Fatal("an unmounted effect started its queued replacement")
	}
	if _, _, ok := state.Take(); ok {
		t.Fatal("an unmounted effect published its cancelled result")
	}
}

func TestMemoEffectPageSlotsRemainValidWhenRemovingTheFirst(t *testing.T) {
	run := func(ctx context.Context) (int, error) { <-ctx.Done(); return 0, ctx.Err() }
	first, second := ui.NewEffect[int, int](run), ui.NewEffect[int, int](run)
	show := true
	view := func() {
		if show {
			ui.Key("first")
			ui.Memo(func() { ui.Effect(first, 1) })
		}
		ui.Key("second")
		ui.Memo(func() { ui.Effect(second, 1) })
	}
	mp := newMemoPage()
	mp.draw(view)
	show = false
	mp.draw(view)
	if effects := mp.page.GetEffects(); len(effects) != 1 || effects[0] != second {
		t.Fatal("removing an effect corrupted the remaining page slot")
	}
	mp.page.Close()
}
