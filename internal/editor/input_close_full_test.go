package editor

import (
	"strings"
	"testing"
	"time"
)

// A handler whose queue is full when it is stopped still stops: its reader
// is blocked queueing a byte, not reading, so it cannot see the interrupt
// until the queue is emptied. A caller who sent more than the queue holds
// and hung up left the session waiting here for ever.
func TestCloseAndWaitWithFullQueue(t *testing.T) {
	ih := NewInputHandler(&interruptReader{data: []byte(strings.Repeat("x", 300))})
	waitQueued(t, ih, cap(ih.incoming))

	stopped := make(chan struct{})
	go func() {
		ih.CloseAndWait()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("CloseAndWait did not return with a full queue")
	}
}
