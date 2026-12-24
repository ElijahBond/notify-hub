package campaign

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestCampaign_Schedule(t *testing.T) {
	current := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	future := current.Add(10 * time.Minute)
	past := current.Add(-10 * time.Minute)

	tests := []struct {
		name               string
		initialStatus      CampaignStatus
		scheduledAt        time.Time // время, на которое мы пытаемся запланировать рассылку
		initialScheduledAt time.Time // время, на которое рассылка уже запланирована до вызова метода
		expectedTime       time.Time // время, ожидаемое после отказа
		expectedStatus     CampaignStatus
		expectedErr        error
	}{
		{
			name:               "schedule draft in future",
			initialStatus:      Draft,
			scheduledAt:        future,
			initialScheduledAt: time.Time{},
			expectedTime:       future,
			expectedStatus:     Scheduled,
			expectedErr:        nil,
		},
		{
			name:               "reject draft in past",
			initialStatus:      Draft,
			scheduledAt:        past,
			initialScheduledAt: time.Time{},
			expectedTime:       time.Time{},
			expectedStatus:     Draft,
			expectedErr:        ErrInvalidTime,
		},
		{
			name:               "reject draft in current time",
			initialStatus:      Draft,
			scheduledAt:        current,
			initialScheduledAt: time.Time{},
			expectedTime:       time.Time{},
			expectedStatus:     Draft,
			expectedErr:        ErrInvalidTime,
		}, {
			name:               "reject scheduling already scheduled time",
			initialStatus:      Scheduled,
			scheduledAt:        future.Add(20 * time.Minute),
			initialScheduledAt: future,
			expectedTime:       future,
			expectedStatus:     Scheduled,
			expectedErr:        ErrInvalidCampaignStatus,
		},
		//
		{
			name:               "reject same active status",
			initialStatus:      Active,
			scheduledAt:        future,
			initialScheduledAt: time.Time{},
			expectedTime:       time.Time{},
			expectedStatus:     Active,
			expectedErr:        ErrInvalidCampaignStatus,
		},
		{
			name:               "reject same completed status",
			initialStatus:      Completed,
			scheduledAt:        future,
			initialScheduledAt: time.Time{},
			expectedTime:       time.Time{},
			expectedStatus:     Completed,
			expectedErr:        ErrInvalidCampaignStatus,
		},
		{
			name:               "reject same cancelled status",
			initialStatus:      Cancelled,
			scheduledAt:        future,
			initialScheduledAt: time.Time{},
			expectedTime:       time.Time{},
			expectedStatus:     Cancelled,
			expectedErr:        ErrInvalidCampaignStatus,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			camp := Campaign{
				status:      tt.initialStatus,
				scheduledAt: nil,
			}
			if tt.initialStatus == Scheduled {
				camp.scheduledAt = &tt.initialScheduledAt
			}

			err := camp.Schedule(current, tt.scheduledAt)
			if !errors.Is(err, tt.expectedErr) {
				t.Errorf("want=%v, got=%v", tt.expectedErr, err)
			}

			if camp.status != tt.expectedStatus {
				t.Errorf("want=%v, got=%v", tt.expectedStatus, camp.status)
			}

			if tt.expectedTime.IsZero() && camp.scheduledAt != nil {
				t.Errorf("want=%v, got=%v", tt.expectedTime, camp.scheduledAt)
			}

			if !tt.expectedTime.IsZero() && camp.scheduledAt == nil {
				t.Fatalf("want=%v, got=%v", tt.expectedTime, camp.scheduledAt)
			}

			if camp.scheduledAt != nil && !tt.expectedTime.Equal(*camp.scheduledAt) {
				t.Fatalf("want=%v, got=%v", tt.expectedTime, camp.scheduledAt)
			}
		})
	}
}

func TestCampaign_Reschedule(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	original := now.Add(3 * time.Hour)
	earlier := now.Add(2 * time.Hour)
	later := now.Add(6 * time.Hour)

	newCampaign := func(status CampaignStatus) Campaign {
		camp := Campaign{
			id:         1,
			creatorID:  2,
			audienceID: 3,
			status:     status,
			message:    Message{messageType: textType, text: "Hello"},
			createdAt:  now.Add(-3 * time.Hour),
		}
		switch status {
		case Scheduled:
			scheduledAt := original
			camp.scheduledAt = &scheduledAt
		case Active, Completed:
			startedAt := now.Add(-2 * time.Hour)
			camp.startedAt = &startedAt
		}
		if status == Completed || status == Cancelled {
			closedAt := now.Add(-time.Hour)
			camp.closedAt = &closedAt
		}
		return camp
	}

	tests := []struct {
		name           string
		initialStatus  CampaignStatus
		newScheduledAt time.Time
		expectedErr    error
	}{
		{"move launch earlier", Scheduled, earlier, nil},
		{"move launch later", Scheduled, later, nil},
		{"reject current time", Scheduled, now, ErrInvalidTime},
		{"reject past time", Scheduled, now.Add(-time.Hour), ErrInvalidTime},
		{"reject draft", Draft, original, ErrInvalidCampaignStatus},
		{"reject active campaign", Active, original, ErrInvalidCampaignStatus},
		{"reject completed campaign", Completed, original, ErrInvalidCampaignStatus},
		{"reject cancelled campaign", Cancelled, original, ErrInvalidCampaignStatus},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Создаём два экземпляра, чтобы они не делили указатели на время.
			camp := newCampaign(tt.initialStatus)
			want := newCampaign(tt.initialStatus)
			if tt.expectedErr == nil {
				want.scheduledAt = &tt.newScheduledAt
			}

			err := camp.Reschedule(now, tt.newScheduledAt)
			if !errors.Is(err, tt.expectedErr) {
				t.Errorf("Reschedule() error = %v, want %v", err, tt.expectedErr)
			}
			if !reflect.DeepEqual(camp, want) {
				t.Errorf("Reschedule() scheduledAt = %v, want %v\ngot  %+v\nwant %+v",
					camp.scheduledAt, want.scheduledAt, camp, want)
			}
		})
	}
}

// Каждый вызов создаёт независимые значения времени для проверки всего агрегата.
func campaignForTransition(status CampaignStatus, now time.Time) Campaign {
	c := Campaign{
		id: 1, creatorID: 2, audienceID: 3,
		status:    status,
		message:   Message{messageType: textType, text: "Hello"},
		createdAt: now.Add(-4 * time.Hour),
	}
	if status != Draft {
		scheduled := now.Add(-3 * time.Hour)
		c.scheduledAt = &scheduled
	}
	if status == Active || status == Completed || status == Cancelled {
		started := now.Add(-2 * time.Hour)
		c.startedAt = &started
	}
	if status == Completed || status == Cancelled {
		closed := now.Add(-time.Hour)
		c.closedAt = &closed
	}
	return c
}

func TestCampaign_Transitions(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour)
	statuses := []CampaignStatus{Draft, Scheduled, Active, Completed, Cancelled}
	tests := []struct {
		from    CampaignStatus
		allowed map[CampaignStatus]bool
	}{
		{Draft, map[CampaignStatus]bool{Scheduled: true, Active: true, Cancelled: true}},
		{Scheduled, map[CampaignStatus]bool{Draft: true, Active: true, Cancelled: true}},
		{Active, map[CampaignStatus]bool{Completed: true, Cancelled: true}},
		{Completed, nil},
		{Cancelled, nil},
	}

	for _, tt := range tests {
		for _, to := range statuses {
			t.Run(string(tt.from)+"_to_"+string(to), func(t *testing.T) {
				camp := campaignForTransition(tt.from, now)
				want := campaignForTransition(tt.from, now)
				var wantErr error
				if !tt.allowed[to] {
					wantErr = ErrInvalidCampaignStatus
				} else {
					want.status = to
					switch to {
					case Draft:
						want.scheduledAt = nil
					case Scheduled:
						want.scheduledAt = &future
					case Active:
						want.startedAt = &now
					case Completed, Cancelled:
						want.closedAt = &now
					}
				}

				var err error
				switch to {
				case Draft:
					err = camp.Unschedule()
				case Scheduled:
					err = camp.Schedule(now, future)
				case Active:
					err = camp.Start(now)
				case Completed:
					err = camp.Complete(now)
				case Cancelled:
					err = camp.Cancel(now)
				}
				if !errors.Is(err, wantErr) {
					t.Errorf("error = %v, want %v", err, wantErr)
				}
				if !reflect.DeepEqual(camp, want) {
					t.Errorf("got %+v\nwant %+v", camp, want)
				}
			})
		}
	}
}

func TestCampaign_TransitionTimes(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	scheduled := campaignForTransition(Scheduled, now)
	active := campaignForTransition(Active, now)
	tests := []struct {
		name       string
		from       CampaignStatus
		action     func(*Campaign, time.Time) error
		at         time.Time
		wantStatus CampaignStatus
		wantErr    error
	}{
		{"start before creation", Draft, (*Campaign).Start, scheduled.createdAt.Add(-time.Nanosecond), Draft, ErrInvalidTime},
		{"start at creation", Draft, (*Campaign).Start, scheduled.createdAt, Active, nil},
		{"start before scheduled time", Scheduled, (*Campaign).Start, scheduled.scheduledAt.Add(-time.Nanosecond), Scheduled, ErrInvalidTime},
		{"start exactly on time", Scheduled, (*Campaign).Start, *scheduled.scheduledAt, Active, nil},
		{"cancel before creation", Draft, (*Campaign).Cancel, scheduled.createdAt.Add(-time.Nanosecond), Draft, ErrInvalidTime},
		{"cancel at creation", Draft, (*Campaign).Cancel, scheduled.createdAt, Cancelled, nil},
		{"cancel before scheduled time", Scheduled, (*Campaign).Cancel, scheduled.scheduledAt.Add(-time.Minute), Cancelled, nil},
		{"cancel before actual start", Active, (*Campaign).Cancel, active.startedAt.Add(-time.Nanosecond), Active, ErrInvalidTime},
		{"cancel at actual start", Active, (*Campaign).Cancel, *active.startedAt, Cancelled, nil},
		{"complete before actual start", Active, (*Campaign).Complete, active.startedAt.Add(-time.Nanosecond), Active, ErrInvalidTime},
		{"complete at actual start", Active, (*Campaign).Complete, *active.startedAt, Completed, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			camp := campaignForTransition(tt.from, now)
			want := campaignForTransition(tt.from, now)
			if tt.wantErr == nil {
				want.status = tt.wantStatus
				if tt.wantStatus == Active {
					want.startedAt = &tt.at
				} else {
					want.closedAt = &tt.at
				}
			}

			err := tt.action(&camp, tt.at)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, want %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(camp, want) {
				t.Errorf("got %+v\nwant %+v", camp, want)
			}
		})
	}
}

func TestCampaign_Deadline(t *testing.T) {
	now := time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)
	// По расписанию запуск в 15:00, фактический запуск в 16:00.
	deadline := time.Date(2026, 12, 24, 4, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		status CampaignStatus
		want   *time.Time
	}{
		{"draft", Draft, nil},
		{"scheduled", Scheduled, nil},
		{"active", Active, &deadline},
		{"completed", Completed, &deadline},
		{"cancelled before launch", Cancelled, nil},
		{"cancelled after launch", Cancelled, &deadline},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			camp := campaignForTransition(tt.status, now)
			before := campaignForTransition(tt.status, now)
			if tt.status == Cancelled && tt.want == nil {
				camp.startedAt = nil
				before.startedAt = nil
			}

			got := camp.Deadline()
			if !reflect.DeepEqual(camp, before) {
				t.Error("Deadline() changed campaign")
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Deadline() = %v, want %v", got, tt.want)
			}
		})
	}
}
