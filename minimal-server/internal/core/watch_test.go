package core

import "testing"

func TestWatchHubCoalesceAndUnsubscribe(t *testing.T) {
	hub := &WatchHub{}
	ch1, stop1 := hub.Subscribe()
	ch2, stop2 := hub.Subscribe()
	defer stop2()

	// Multiple notifications before reading coalesce into one signal without blocking.
	hub.Notify()
	hub.Notify()

	select {
	case <-ch1:
	default:
		t.Fatal("ch1 did not receive notification")
	}
	select {
	case <-ch1:
		t.Fatal("ch1 received duplicate notification")
	default:
	}

	// Unsubscribing stops further notifications to ch1 while ch2 still receives them.
	stop1()
	<-ch2
	hub.Notify()

	select {
	case <-ch1:
		t.Fatal("unsubscribed ch1 received notification")
	default:
	}
	select {
	case <-ch2:
	default:
		t.Fatal("ch2 did not receive notification")
	}
}
