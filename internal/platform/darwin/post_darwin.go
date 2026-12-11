// Portable: macOS and iOS

package darwin

/*
#include "post_darwin.h"
*/
import "C"

import "sync"

type applicationPostQueue struct {
	sync.Mutex
	pending    []func()
	running    bool
	loopActive bool
}

// postQueue is the work other goroutines posted to the event-loop thread. One
// application runs in a process, so one queue is enough; the lock defines the
// order concurrent callers are accepted in. The native loop drains it before
// closing admission at the final-window boundary.
var postQueue applicationPostQueue

func (queue *applicationPostQueue) start() {
	queue.Lock()
	queue.running = true
	queue.loopActive = false
	queue.Unlock()
}

func (queue *applicationPostQueue) startLoop() {
	queue.Lock()
	queue.loopActive = true
	queue.Unlock()
}

func (queue *applicationPostQueue) stopAndDrain() {
	queue.Lock()
	queue.running = false
	queue.loopActive = false
	queue.Unlock()
	queue.drain()
}

func (queue *applicationPostQueue) pauseAndDrain() {
	queue.drain()
}

func (queue *applicationPostQueue) tryStop() bool {
	queue.Lock()
	defer queue.Unlock()
	if len(queue.pending) != 0 {
		return false
	}
	queue.running = false
	queue.loopActive = false
	return true
}

func (queue *applicationPostQueue) post(fn func()) bool {
	return queue.enqueue(fn, false)
}

func (queue *applicationPostQueue) postIfLoopActive(fn func()) bool {
	return queue.enqueue(fn, true)
}

func (queue *applicationPostQueue) enqueue(fn func(), requireLoop bool) bool {
	if fn == nil {
		return false
	}
	queue.Lock()
	if !queue.running || requireLoop && !queue.loopActive {
		queue.Unlock()
		return false
	}
	queue.pending = append(queue.pending, fn)
	queue.Unlock()
	return true
}

func (queue *applicationPostQueue) take() func() {
	queue.Lock()
	defer queue.Unlock()
	if len(queue.pending) == 0 {
		return nil
	}
	fn := queue.pending[0]
	queue.pending[0] = nil
	queue.pending = queue.pending[1:]
	return fn
}

func (queue *applicationPostQueue) drain() {
	for fn := queue.take(); fn != nil; fn = queue.take() {
		fn()
	}
}

func startApplicationPosts() {
	postQueue.start()
}

func startApplicationEventLoopPosts() {
	postQueue.startLoop()
}

func stopApplicationPosts() {
	postQueue.stopAndDrain()
}

func applicationPostsRunning() bool {
	postQueue.Lock()
	defer postQueue.Unlock()
	return postQueue.running
}

// PostIfRunning queues fn only once the application event loop has started.
// Accepted functions are drained on the main thread before the loop stops.
func PostIfRunning(fn func()) bool {
	if !postQueue.postIfLoopActive(fn) {
		return false
	}
	C.viva_application_post()
	return true
}

// Post runs fn on the main queue. It never blocks.
func Post(fn func()) {
	if !postQueue.post(fn) {
		return
	}
	C.viva_application_post()
}

//export vivaApplicationDrain
func vivaApplicationDrain() {
	postQueue.drain()
}

//export vivaApplicationPausePosts
func vivaApplicationPausePosts() {
	postQueue.pauseAndDrain()
}

//export vivaApplicationStopPosts
func vivaApplicationStopPosts() C.int {
	if postQueue.tryStop() {
		return 1
	}
	return 0
}

func (application *nativeApplication) Post(fn func()) { Post(fn) }
