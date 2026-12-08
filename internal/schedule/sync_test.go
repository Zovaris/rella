package schedule

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"rella/internal/config"
)

type syncScheduler struct {
	Scheduler
	jobs      map[string]JobSpec
	paused    map[string]bool
	failLabel string
}

func (s *syncScheduler) Inspect(label string) (JobInfo, error) {
	job, ok := s.jobs[label]
	if !ok {
		return JobInfo{}, os.ErrNotExist
	}
	return JobInfo{Binary: job.Binary, ConfigPath: job.ConfigPath, Paused: s.paused[label]}, nil
}

func (s *syncScheduler) Install(job JobSpec) error {
	s.jobs[job.Label] = job
	delete(s.paused, job.Label)
	if job.Label == s.failLabel {
		return errors.New("install failed after writing the job")
	}
	return nil
}

func (s *syncScheduler) Uninstall(label string) error {
	delete(s.jobs, label)
	return nil
}

func (s *syncScheduler) Pause(label string) error {
	s.paused[label] = true
	return nil
}

func TestSyncJobsRestoresSchedulerAfterFailure(t *testing.T) {
	base := config.Default()
	original := base.Jobs[0]
	updated := original
	updated.Schedule.Hour++
	added := original
	added.Name = "added"
	removed := original
	removed.Name = "removed"
	base.Jobs = append(base.Jobs, removed)
	path := filepath.Join(t.TempDir(), "config.toml")
	for _, failDuringInstall := range []bool{true, false} {
		sched := &syncScheduler{
			jobs: map[string]JobSpec{
				Label:                  NewSpec(original, "old-rella", path),
				LabelFor(removed.Name): NewSpec(removed, "old-rella", path),
			},
			paused: map[string]bool{Label: true},
		}
		if failDuringInstall {
			sched.failLabel = LabelFor(added.Name)
		}
		saveCalled := false
		err := SyncJobs(sched, path, "rella", base, []config.Job{updated, added}, []string{removed.Name}, func() error {
			saveCalled = true
			return errors.New("save failed")
		})
		if err == nil || saveCalled == failDuringInstall {
			t.Fatalf("unexpected outcome: save called = %v, error = %v", saveCalled, err)
		}
		if len(sched.jobs) != 2 || sched.jobs[Label] != NewSpec(original, "old-rella", path) ||
			sched.jobs[LabelFor(removed.Name)] != NewSpec(removed, "old-rella", path) || !sched.paused[Label] {
			t.Fatalf("scheduler was not restored: %+v (paused: %v)", sched.jobs, sched.paused)
		}
	}
}
