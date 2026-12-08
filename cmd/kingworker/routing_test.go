package main

import (
	"encoding/json"
	"testing"

	"github.com/nats-io/nats.go"
	"github.com/thinktt/yowking/pkg/models"
)

func TestGetMoveRequestRouting(t *testing.T) {
	for _, test := range []struct{ tag, want string }{
		{tag: "", want: "default"},
		{tag: "arena", want: "arena"},
	} {
		subject, consumer := getMoveRequestRouting(test.tag)
		if subject != "move-req."+test.want || consumer != "kingworkers-"+test.want {
			t.Errorf("getMoveRequestRouting(%q) = %q, %q", test.tag, subject, consumer)
		}
	}
}

type publishedReply struct {
	nats.JetStreamContext
	subject string
	data    []byte
}

func (p *publishedReply) Publish(subject string, data []byte, _ ...nats.PubOpt) (*nats.PubAck, error) {
	p.subject = subject
	p.data = data
	return &nats.PubAck{}, nil
}

func TestPublishMoveResponseRoutesByAPITag(t *testing.T) {
	for _, test := range []struct{ workerTag, apiTag, wantWorker, wantAPI string }{
		{wantWorker: "default", wantAPI: "default"},
		{workerTag: "arena", apiTag: "staging", wantWorker: "arena", wantAPI: "staging"},
	} {
		req := models.MoveReq{
			GameId: "game123", WorkerTag: test.workerTag, ApiTag: test.apiTag,
			Moves: []string{"e2e4"},
		}
		js := &publishedReply{}
		if err := publishMoveResponse(js, req, models.MoveData{CoordinateMove: "e7e5"}); err != nil {
			t.Fatal(err)
		}
		if want := "move-res." + test.wantAPI; js.subject != want {
			t.Errorf("response subject = %q, want %q", js.subject, want)
		}
		var got models.MoveData
		if err := json.Unmarshal(js.data, &got); err != nil {
			t.Fatal(err)
		}
		if got.GameId != req.GameId || got.WorkerTag != test.wantWorker || got.Index != len(req.Moves) || got.CoordinateMove != "e7e5" {
			t.Errorf("unexpected response payload: %s", js.data)
		}
	}
}
