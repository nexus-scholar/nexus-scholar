//go:build windows || linux || darwin || freebsd || netbsd || openbsd || dragonfly

package instance_test

import (
	"errors"
	"testing"

	"app/internal/instance"
)

func TestASecondLockOnTheSameRootIsRefused(t *testing.T) {
	dir := t.TempDir()

	first, err := instance.Acquire(dir)
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	defer first.Release()

	if _, err := instance.Acquire(dir); !errors.Is(err, instance.ErrAlreadyRunning) {
		t.Fatalf("second acquire error = %v, want ErrAlreadyRunning", err)
	}
}

func TestReleasingAllowsTheRootToBeLockedAgain(t *testing.T) {
	dir := t.TempDir()

	first, err := instance.Acquire(dir)
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	if err := first.Release(); err != nil {
		t.Fatalf("release: %v", err)
	}

	second, err := instance.Acquire(dir)
	if err != nil {
		t.Fatalf("second acquire after release: %v", err)
	}
	if err := second.Release(); err != nil {
		t.Fatalf("second release: %v", err)
	}
}
