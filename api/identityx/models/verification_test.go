package models_test

import (
	"testing"
	"time"

	"IdentityX/models"
)

// walk advances a state day by day. Each step is a day and whether the
// project meets everything then.
type walk struct {
	t     *testing.T
	state models.VerificationState
	start time.Time
	now   time.Time
}

func (w *walk) at(day int, met bool, people int, want models.VerificationNotice) {
	w.t.Helper()
	w.since(day, met, people, nil, want)
}

func (w *walk) since(day int, met bool, people int, since *int, want models.VerificationNotice) {
	w.t.Helper()
	w.now = w.start.AddDate(0, 0, day)
	var began *time.Time
	if since != nil {
		began = new(w.start.AddDate(0, 0, *since))
	}
	if got := w.state.Advance(met, people, began, w.now); got != want {
		w.t.Fatalf("day %d: told %q, want %q", day, got, want)
	}
}

func (w *walk) wantGrace(day int) {
	w.t.Helper()
	if w.state.GraceEndsAt == nil || !w.state.GraceEndsAt.Equal(w.start.AddDate(0, 0, day)) {
		w.t.Fatalf("the grace ends %v, want day %d", w.state.GraceEndsAt, day)
	}
}

func newWalk(t *testing.T, existing bool) *walk {
	t.Helper()
	w := &walk{t: t, start: time.Date(2027, 1, 1, 6, 0, 0, 0, time.UTC)}
	if existing {
		w.state.GraceReason, w.state.GraceEndsAt = new(models.GraceExistingProject), new(w.start.AddDate(0, 0, 60))
	}
	return w
}

func TestGraceOfAnExistingProject(t *testing.T) {
	w := newWalk(t, true)
	w.at(0, false, 228, models.NoticeGraceStarted)
	for day := 1; day < 55; day++ {
		w.at(day, false, 228, "")
	}
	w.at(55, false, 228, models.NoticeGraceEnding)
	w.at(56, false, 228, "")
	if !w.state.InGrace(w.start.AddDate(0, 0, 60).Add(-time.Second)) {
		t.Error("the grace has to last to its last second")
	}
	w.at(60, false, 228, models.NoticeUserLimit)
	w.at(61, false, 228, "")
}

func TestGraceOfALostRequirement(t *testing.T) {
	w := newWalk(t, false)
	w.at(0, true, 90, "")
	w.at(10, true, 90, "")
	w.at(11, false, 90, models.NoticeVerificationLost)
	w.wantGrace(41)
	w.at(12, false, 90, "")
	w.at(36, false, 90, models.NoticeGraceEnding)
	w.at(37, false, 90, "")
	w.at(38, true, 90, "")
	if w.state.InGrace(w.now) {
		t.Error("meeting the requirement again ends the grace")
	}

	// Losing it again soon goes on with what was left, and is told once.
	w.at(39, false, 90, models.NoticeVerificationLost)
	w.wantGrace(41)
	w.at(40, false, 90, "")
	w.at(41, false, 90, models.NoticeUserLimit)

	// And with nothing when nothing is left, however often.
	w.at(45, true, 90, "")
	w.at(60, false, 90, models.NoticeVerificationLost)
	if w.state.InGrace(w.now) {
		t.Fatal("a grace after a grace")
	}
	w.at(61, false, 90, "")

	// 30 days verified in a row earn a whole one again; 29 don't.
	w.at(70, true, 90, "")
	w.at(99, false, 90, models.NoticeVerificationLost)
	if w.state.InGrace(w.now) {
		t.Fatal("29 days aren't enough")
	}
	w.at(100, true, 90, "")
	w.at(130, false, 90, models.NoticeVerificationLost)
	w.wantGrace(160)
}

// Being verified for a while never costs an older project its 60 days.
func TestLostRequirementKeepsTheLongerGrace(t *testing.T) {
	w := newWalk(t, true)
	w.at(0, false, 10, models.NoticeGraceStarted)
	w.at(5, true, 10, "")
	w.at(8, false, 10, models.NoticeVerificationLost)
	w.wantGrace(60)
	w.at(20, true, 10, "")
	w.at(58, false, 10, models.NoticeVerificationLost)
	w.wantGrace(88)
}

// The domain has a grace of 7 days of its own, which counts.
func TestGraceCountsFromWhenItFailed(t *testing.T) {
	w := newWalk(t, false)
	w.at(0, true, 90, "")
	w.since(107, false, 90, new(100), models.NoticeVerificationLost)
	w.wantGrace(130)

	// But never from before the project was verified.
	w = newWalk(t, false)
	w.at(5, true, 90, "")
	w.since(10, false, 90, new(3), models.NoticeVerificationLost)
	w.wantGrace(35)
}

// A notice that already comes in the last 5 days needs no reminder.
func TestLateNoticeIsNotRepeated(t *testing.T) {
	w := newWalk(t, true)
	w.at(57, false, 90, models.NoticeGraceStarted)
	w.at(58, false, 90, "")
}

func TestUserLimitWarning(t *testing.T) {
	w := newWalk(t, false)
	for day, c := range []struct {
		met    bool
		people int
		want   models.VerificationNotice
	}{
		{false, 39, ""},
		{false, 40, models.NoticeUserLimit},
		{false, 41, ""},
		{false, 39, ""}, // people come and go around it
		{false, 40, ""},
		{false, 35, ""},
		{false, 40, ""},
		{false, 34, ""}, // it emptied: the next approach is another one
		{false, 40, models.NoticeUserLimit},
		{true, 41, ""},
		{true, 49, ""}, // never while it's verified
	} {
		w.at(day, c.met, c.people, c.want)
	}
}
