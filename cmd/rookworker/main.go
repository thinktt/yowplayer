package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/sirupsen/logrus"
	"github.com/thinktt/yowking/internal/books"
	"github.com/thinktt/yowking/internal/moves"
	"github.com/thinktt/yowking/pkg/models"
	"github.com/thinktt/yowking/pkg/personalities"
)

var log = logrus.New()

const (
	moveAckWaitTime      = 30 * time.Second
	moveProgressInterval = 15 * time.Second
)

func main() {
	err := personalities.Load()
	if err != nil {
		log.Fatalf("Error loading personalities or clock times: %v", err)
	}

	if os.Getenv("CACHE_ALL_BOOKS") == "true" {
		err = books.PreloadBooks()
	}
	if err != nil {
		log.Fatalf("Error preloading opening books: %v", err)
	}

	token := os.Getenv("NATS_TOKEN")
	if token == "" {
		log.Fatal("NATS_TOKEN environment variable is not set")
	}

	workerTag := os.Getenv("WORKER_TAG")
	moveReqSubject, consumerName := getMoveRequestRouting(workerTag)

	natsUrl := os.Getenv("NATS_URL")
	if natsUrl == "" {
		log.Println("NATS_URL not set, using:", nats.DefaultURL)
		natsUrl = nats.DefaultURL
	} else {
		log.Println("NATS_URL set to:", natsUrl)
	}

	nc, err := nats.Connect(natsUrl, nats.Token(token))
	if err != nil {
		log.Fatalf("Error connecting to NATS: %v", err)
	}

	// Create a JetStream Context
	js, err := nc.JetStream()
	if err != nil {
		log.Fatalf("Error creating JetStream context: %v", err)
	}

	// Create move-req-stream
	_, err = js.AddStream(&nats.StreamConfig{
		Name:     "move-req-stream",
		Subjects: []string{"move-req.*"},
	})
	if err != nil {
		log.Printf("Failed to create stream: %v", err)
	} else {
		log.Println("move-req-stream found or created")
	}

	// Create move-res-stream
	_, err = js.AddStream(&nats.StreamConfig{
		Name:     "move-res-stream",
		Subjects: []string{"move-res.*"},
	})
	if err != nil {
		log.Printf("Failed to create stream: %v", err)
	} else {
		log.Println("move-res-stream found or created")
	}

	// Set up the pull subscription so the worker can fetch and acknowledge move requests
	// AckWait tells JetStream how long to wait for an acknowledgement before retrying delivery
	sub, err := js.PullSubscribe(
		moveReqSubject,
		consumerName,
		nats.ManualAck(),
		nats.AckWait(moveAckWaitTime),
	)
	if err != nil {
		log.Fatalf("Error subscribing to stream queue: %v", err)
	}

	// the JetStream is set up, start the worker
	runWorker(js, sub)
}

func runWorker(js nats.JetStreamContext, sub *nats.Subscription) {
	for sub.IsValid() {
		msgs, err := sub.Fetch(1)
		if err != nil && err == nats.ErrTimeout {
			continue
		}

		if err != nil {
			log.Errorf("Error fetching messages: %v", err)
			continue
		}

		if len(msgs) == 0 {
			log.Println("an empty message slice was returned")
			continue
		}
		m := msgs[0]

		meta, err := m.Metadata()
		if err != nil {
			log.Errorf("Error retrieving message metadata: %v", err)
		} else {
			log.Println("Received message seq:", meta.Sequence.Stream, "msgId:", meta.Sequence.Consumer)
		}

		// Create a new instance of engine.Settings
		var moveReq models.MoveReq

		// attempt to unmarshall the message
		// if the message is malformed use m.Term to cancel the message in nats
		// m.Term let's nats record the message was rejeted and should not be resent
		err = json.Unmarshal(m.Data, &moveReq)
		if err != nil {
			errMsg := fmt.Sprintf("Error unmarshaling data: %v", err)
			log.Error(errMsg)

			err = m.Term()
			if err != nil {
				log.Errorf("Error dropping malformed move request: %v", err)
			}
			continue
		}

		// since we have move-req data we can now log with context
		logContext := logrus.WithFields(logrus.Fields{
			"gameId":    moveReq.GameId,
			"moveNo":    len(moveReq.Moves),
			"workerTag": moveReq.WorkerTag,
		})

		// start a moveReqHearbeat contiually let's NATS know via m.InProgress
		// that the worker is alive and working and to extend the moveTimer
		heartbeat := moveReqHearbeat{}
		heartbeat.Start(m, logContext)

		moveRes, err := moves.HandleMoveReq(moveReq)
		if err != nil {
			logContext.Errorf("Error handling move request: %v", err)
			errMsg := err.Error()
			moveRes = models.MoveData{Err: &errMsg}
		}

		err = publishMoveResponse(js, moveReq, moveRes)
		if err != nil {
			heartbeat.Stop()
			logContext.Errorf("Error publishing move response: %v", err)
			continue
		}
		heartbeat.Stop()
		logContext.Println("successfully published move response")
		err = m.Ack()
		if err != nil {
			logContext.Errorf("Error acknowledging move request: %v", err)
		}
	}
}

type moveReqHearbeat struct {
	stop    chan struct{}
	stopped chan struct{}
}

func (h *moveReqHearbeat) Start(m *nats.Msg, logContext *logrus.Entry) {
	h.stop = make(chan struct{})
	h.stopped = make(chan struct{})
	go func() {
		defer close(h.stopped)
		ticker := time.NewTicker(moveProgressInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				err := m.InProgress()
				if err != nil {
					logContext.Warnf("Error extending move request acknowledgement: %v", err)
				}
			case <-h.stop:
				return
			}
		}
	}()
}

func (h *moveReqHearbeat) Stop() {
	close(h.stop)
	<-h.stopped
}

func getTagOrDefault(tag string) string {
	if tag == "" {
		return "default"
	}
	return tag
}

func getMoveRequestRouting(workerTag string) (string, string) {
	workerTag = getTagOrDefault(workerTag)
	subject := "move-req." + workerTag
	consumerName := "kingworkers-" + workerTag
	return subject, consumerName
}

// send the reply to the API instance that requested the move
func publishMoveResponse(js nats.JetStreamContext, moveReq models.MoveReq, moveData models.MoveData) error {
	moveData.GameId = moveReq.GameId
	moveData.WorkerTag = getTagOrDefault(moveReq.WorkerTag)
	moveData.Index = len(moveReq.Moves)
	moveData.Host = os.Getenv("WORKER_HOST")

	// Convert your moveData to JSON
	data, err := json.Marshal(moveData)
	if err != nil {
		return err
	}

	subject := "move-res." + getTagOrDefault(moveReq.ApiTag)

	// Publish the data
	_, err = js.Publish(subject, data)
	if err != nil {
		return err
	}

	return nil
}
