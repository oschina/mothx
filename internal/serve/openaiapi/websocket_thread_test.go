package openaiapi

import (
	"testing"
	"time"
)

func TestWatchRunWebSocketResyncStopsOnSubscriptionDone(t *testing.T) {
	resync := make(chan struct{})
	subscriptionDone := make(chan struct{})
	socketDone := make(chan struct{})
	closed := make(chan struct{}, 1)

	go watchRunWebSocketResync(resync, subscriptionDone, socketDone, func() { closed <- struct{}{} })
	close(subscriptionDone)

	select {
	case <-closed:
		t.Fatal("ordinary unsubscribe closed the websocket")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestWatchRunWebSocketResyncClosesOnOverflow(t *testing.T) {
	resync := make(chan struct{})
	subscriptionDone := make(chan struct{})
	socketDone := make(chan struct{})
	closed := make(chan struct{}, 1)

	go watchRunWebSocketResync(resync, subscriptionDone, socketDone, func() { closed <- struct{}{} })
	close(resync)

	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("broker overflow did not close the websocket")
	}
}
