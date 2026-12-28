package deliverytask

import (
	"reflect"
	"testing"
	"time"
)

var start = time.Date(2026, 1, 1, 10, 1, 0, 0, time.UTC)

func TestNewDeliveryTask(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		subscriber, campaign int64
		want                 error
	}{
		{"valid", 11, 22, nil},
		{"zero subscriber", 0, 22, ErrInvalidSubscriberID},
		{"negative subscriber", -1, 22, ErrInvalidSubscriberID},
		{"zero campaign", 11, 0, ErrInvalidCampaignID},
		{"negative campaign", 11, -1, ErrInvalidCampaignID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task, err := NewDeliveryTask(tc.subscriber, tc.campaign)
			if err != tc.want {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if err != nil {
				if task != nil {
					t.Fatal("returned task on error")
				}
				return
			}
			want := DeliveryTask{subscriberID: 11, campaignID: 22, status: Pending}
			if task == nil || *task != want {
				t.Fatalf("unexpected task: %+v", task)
			}
		})
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func snapshot(task DeliveryTask) DeliveryTask {
	if task.startedAt != nil {
		task.startedAt = newTime(*task.startedAt)
	}
	if task.completedAt != nil {
		task.completedAt = newTime(*task.completedAt)
	}
	return task
}

func newTime(v time.Time) *time.Time { return &v }

func TestDeliveryTransitions(t *testing.T) {
	statuses := []DeliveryStatus{Pending, Processing, Retry, Sent, Failed, Skipped}
	allowed := map[DeliveryStatus]map[DeliveryStatus]bool{
		Pending:    {Processing: true, Failed: true, Skipped: true},
		Processing: {Sent: true, Retry: true, Failed: true, Skipped: true},
		Retry:      {Pending: true, Failed: true, Skipped: true},
	}
	now := start.Add(time.Minute)
	for _, from := range statuses {
		for _, to := range statuses {
			t.Run(string(from)+"_to_"+string(to), func(t *testing.T) {
				task, err := NewDeliveryTask(11, 22)
				must(t, err)
				if from != Pending {
					must(t, task.StartProcessing(start))
					if from != Processing || to != Skipped {
						must(t, task.StartAttempt())
					}
				}
				switch from {
				case Retry:
					must(t, task.MarkForRetry())
				case Sent:
					must(t, task.MarkSent(start))
				case Failed:
					must(t, task.Fail(start, "permanent"))
				case Skipped:
					must(t, task.MarkForRetry())
					must(t, task.Skip(start, "cancelled"))
				}
				before := snapshot(*task)
				if before.status != from {
					t.Fatalf("unexpected initial status %s", before.status)
				}
				switch to {
				case Pending:
					err = task.Requeue()
				case Processing:
					err = task.StartProcessing(now)
				case Retry:
					err = task.MarkForRetry()
				case Sent:
					err = task.MarkSent(now)
				case Failed:
					err = task.Fail(now, "deadline")
				case Skipped:
					err = task.Skip(now, "unsubscribed")
				}
				if !allowed[from][to] {
					if err != ErrInvalidDeliveryStatus || !reflect.DeepEqual(before, *task) {
						t.Fatalf("expected rejection without changes, got %+v, %v", task, err)
					}
					return
				}
				must(t, err)
				want := before
				want.status = to
				want.attemptInProgress = false
				switch to {
				case Processing:
					want.startedAt = &now
				case Failed, Skipped, Sent:
					want.completedAt = &now
					if to == Failed {
						want.resultReason = "deadline"
					}
					if to == Skipped {
						want.resultReason = "unsubscribed"
					}
				}
				if !reflect.DeepEqual(want, *task) {
					t.Fatalf("got %+v, want %+v", task, want)
				}
			})
		}
	}
}

func TestRepeatedProcessing(t *testing.T) {
	for _, outcome := range []DeliveryStatus{Skipped, Sent} {
		t.Run(string(outcome), func(t *testing.T) {
			task, err := NewDeliveryTask(11, 22)
			must(t, err)
			must(t, task.StartProcessing(start))
			if task.attemptCount != 0 {
				t.Fatal("processing counted as attempt")
			}
			must(t, task.StartAttempt())
			must(t, task.MarkForRetry())
			must(t, task.Requeue())
			now := start.Add(5 * time.Minute)
			must(t, task.StartProcessing(now))
			if task.attemptCount != 1 || task.attemptInProgress {
				t.Fatal("invalid attempt state on retry")
			}
			wantCount := 1
			if outcome == Skipped {
				must(t, task.Skip(now, "blocked"))
			} else {
				must(t, task.StartAttempt())
				wantCount++
				must(t, task.MarkSent(now))
			}
			if task.status != outcome || task.attemptCount != wantCount || task.startedAt == nil || !task.startedAt.Equal(start) || task.completedAt == nil || !task.completedAt.Equal(now) {
				t.Fatalf("unexpected result: %+v", task)
			}
		})
	}
}

func TestRejectedOperations(t *testing.T) {
	pending, err := NewDeliveryTask(11, 22)
	must(t, err)
	processing := *pending
	must(t, processing.StartProcessing(start))
	sending := processing
	must(t, sending.StartAttempt())
	early := start.Add(-time.Second)
	for _, tc := range []struct {
		name string
		task DeliveryTask
		run  func(*DeliveryTask) error
		want error
	}{
		{"attempt outside processing", *pending, (*DeliveryTask).StartAttempt, ErrInvalidDeliveryStatus},
		{"duplicate attempt", sending, (*DeliveryTask).StartAttempt, ErrAttemptInProgress},
		{"retry without request", processing, (*DeliveryTask).MarkForRetry, ErrAttemptNotStarted},
		{"sent without request", processing, func(d *DeliveryTask) error { return d.MarkSent(start) }, ErrAttemptNotStarted},
		{"skip during request", sending, func(d *DeliveryTask) error { return d.Skip(start, "cancelled") }, ErrAttemptInProgress},
		{"zero start", *pending, func(d *DeliveryTask) error { return d.StartProcessing(time.Time{}) }, ErrInvalidTime},
		{"zero finish", *pending, func(d *DeliveryTask) error { return d.Fail(time.Time{}, "deadline") }, ErrInvalidTime},
		{"early finish", sending, func(d *DeliveryTask) error { return d.MarkSent(early) }, ErrInvalidTime},
		{"missing failure reason", sending, func(d *DeliveryTask) error { return d.Fail(start, "") }, ErrEmptyResultReason},
		{"blank skip reason", processing, func(d *DeliveryTask) error { return d.Skip(start, "  ") }, ErrEmptyResultReason},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := snapshot(tc.task)
			if err := tc.run(&tc.task); err != tc.want || !reflect.DeepEqual(before, tc.task) {
				t.Fatalf("got %+v, %v, want unchanged task and %v", tc.task, err, tc.want)
			}
		})
	}
}
