package webhook

import (
	"slices"
	"testing"
	"time"
	"uuid"
)

func TestLanes(t *testing.T) {
	projects := make([]uuid.UUID, maxLanes+2)
	for i := range projects {
		projects[i] = uuid.NewV7()
	}
	due := func(lanes ...uuid.UUID) []*uuid.UUID {
		out := make([]*uuid.UUID, len(lanes))
		for i, lane := range lanes {
			if lane != instanceLane {
				out[i] = &lane
			}
		}
		return out
	}
	base := time.Now()
	tests := map[string]struct {
		running []uuid.UUID
		started map[uuid.UUID]time.Time
		due     []*uuid.UUID
		want    []uuid.UUID
	}{
		"every due lane while slots are free": {
			due:  due(projects[0], instanceLane, projects[1]),
			want: []uuid.UUID{projects[0], instanceLane, projects[1]},
		},
		"a running lane is not started twice": {
			running: []uuid.UUID{projects[0]},
			due:     due(projects[0], projects[1]),
			want:    []uuid.UUID{projects[1]},
		},
		"the instance lane past the project cap": {
			running: projects[:maxLanes],
			due:     due(projects[maxLanes], instanceLane),
			want:    []uuid.UUID{instanceLane},
		},
		"the lane started longest ago gets the last slot": {
			running: projects[2 : maxLanes+1],
			started: map[uuid.UUID]time.Time{projects[0]: base.Add(-time.Second), projects[1]: base.Add(-time.Minute)},
			due:     due(projects[0], projects[1]),
			want:    []uuid.UUID{projects[1]},
		},
		"a lane never started before one that was": {
			running: projects[2 : maxLanes+1],
			started: map[uuid.UUID]time.Time{projects[0]: base.Add(-time.Hour)},
			due:     due(projects[0], projects[1]),
			want:    []uuid.UUID{projects[1]},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			l := newLanes()
			for _, lane := range tc.running {
				l.running[lane] = true
				l.projects++
			}
			for lane, at := range tc.started {
				l.started[lane] = at
			}
			if got := l.start(tc.due, base); !slices.Equal(got, tc.want) {
				t.Fatalf("started %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLanesForgetWhatIsNoLongerDue(t *testing.T) {
	project := uuid.NewV7()
	l := newLanes()
	l.start([]*uuid.UUID{&project, nil}, time.Now())
	l.stop(project)
	l.stop(instanceLane)
	if l.projects != 0 || len(l.running) != 0 {
		t.Fatalf("after stopping every lane: %d projects running, %v", l.projects, l.running)
	}
	l.start(nil, time.Now())
	if len(l.started) != 0 {
		t.Fatalf("lanes with nothing due are still remembered: %v", l.started)
	}
}
