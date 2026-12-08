package main

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/thinktt/yowking/pkg/models"
)

func TestMoveMessageRetriesUntilReplyPublishes(t *testing.T) {
	js, sub := testMoveQueue(t)
	if _, err := js.Publish("move-req", []byte(`{"gameId":"retry-test","apiTag":"retry-test","workerTag":"arena","cmpName":"missing-test-personality"}`)); err != nil {
		t.Fatal(err)
	}
	startTestWorker(t, js, sub)
	// With no response stream, publishing fails and the request must be redelivered.
	waitForConsumer(t, sub, func(info *nats.ConsumerInfo) bool { return info.NumRedelivered > 0 })
	if _, err := js.AddStream(&nats.StreamConfig{Name: "replies", Subjects: []string{"move-res.*"}}); err != nil {
		t.Fatal(err)
	}
	waitForConsumer(t, sub, func(info *nats.ConsumerInfo) bool { return info.AckFloor.Stream == 1 })

	msg, err := js.GetLastMsg("replies", "move-res.retry-test")
	if err != nil {
		t.Fatal(err)
	}
	var reply models.MoveData
	if err := json.Unmarshal(msg.Data, &reply); err != nil {
		t.Fatal(err)
	}
	if reply.GameId != "retry-test" || reply.WorkerTag != "arena" || reply.Err == nil {
		t.Fatalf("expected a correlated error response, got %s", msg.Data)
	}
}

func TestMoveMessageDropsInvalidJSON(t *testing.T) {
	js, sub := testMoveQueue(t)
	if _, err := js.Publish("move-req", []byte(`{`)); err != nil {
		t.Fatal(err)
	}
	startTestWorker(t, js, sub)
	waitForConsumer(t, sub, func(info *nats.ConsumerInfo) bool { return info.AckFloor.Stream == 1 })
}

func testMoveQueue(t *testing.T) (nats.JetStreamContext, *nats.Subscription) {
	t.Helper()
	s, err := server.NewServer(&server.Options{
		Host: "127.0.0.1", Port: -1, JetStream: true, StoreDir: t.TempDir(), NoLog: true, NoSigs: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	go s.Start()
	t.Cleanup(s.Shutdown)
	if !s.ReadyForConnections(5 * time.Second) {
		t.Fatal("NATS did not start")
	}
	nc, err := nats.Connect(s.ClientURL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	js, err := nc.JetStream(nats.MaxWait(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := js.AddStream(&nats.StreamConfig{Name: "requests", Subjects: []string{"move-req"}}); err != nil {
		t.Fatal(err)
	}
	sub, err := js.PullSubscribe("move-req", "workers", nats.ManualAck(), nats.AckWait(100*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	return js, sub
}

func startTestWorker(t *testing.T, js nats.JetStreamContext, sub *nats.Subscription) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		runWorker(js, sub)
		close(done)
	}()
	t.Cleanup(func() {
		_ = sub.Unsubscribe()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("worker did not stop after unsubscribe")
		}
	})
}

func waitForConsumer(t *testing.T, sub *nats.Subscription, ready func(*nats.ConsumerInfo) bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		info, err := sub.ConsumerInfo()
		if err != nil {
			t.Fatal(err)
		}
		if ready(info) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("consumer did not reach expected state")
}
