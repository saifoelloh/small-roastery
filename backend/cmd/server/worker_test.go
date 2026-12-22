package main

import (
	"testing"
	"time"
)

func TestWorkerJobsExpiry(t *testing.T) {
	jobs := workerJobs(nil, nil)
	var found bool
	for _, j := range jobs {
		if j.Name == "expire-orders" {
			found = true
			if j.Every != 5*time.Minute {
				t.Errorf("[ORD-03] expire-orders runs every %s, want 5m0s", j.Every)
			}
			if j.Run == nil {
				t.Error("[ORD-03] expire-orders has no Run")
			}
		}
	}
	if !found {
		t.Errorf("[ORD-03] jobs = %v, want an expire-orders job", jobs)
	}
}

func TestRunRoutesWorkerCommand(t *testing.T) {
	// Without DATABASE_URL the worker must fail on configuration, not with "not implemented".
	t.Setenv("DATABASE_URL", "")
	err := run(t.Context(), "worker", nil)
	if err == nil || err.Error() != "DATABASE_URL is not set" {
		t.Errorf("[ORD-03] worker command error = %v, want DATABASE_URL is not set", err)
	}
}

func TestWorkerJobsClaimAlert(t *testing.T) {
	var found bool
	for _, j := range workerJobs(nil, nil) {
		if j.Name == "claim-alert" {
			found = true
			if j.Every != time.Minute {
				t.Errorf("[NTF-09] claim-alert runs every %s, want 1m0s", j.Every)
			}
		}
	}
	if !found {
		t.Error("[NTF-09] no claim-alert job")
	}
}

func TestWorkerJobsAutoComplete(t *testing.T) {
	var found bool
	for _, j := range workerJobs(nil, nil) {
		if j.Name == "auto-complete" {
			found = true
			if j.Every != time.Hour {
				t.Errorf("[ORD-07] auto-complete runs every %s, want 1h0m0s", j.Every)
			}
		}
	}
	if !found {
		t.Error("[ORD-07] no auto-complete job")
	}
}
