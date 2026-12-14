package instance

import (
	"errors"
	"testing"
)

func TestReopenOpensTheRecordedURLWhenTheLockIsHeld(t *testing.T) {
	dir := t.TempDir()
	guard, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer guard.Release()
	if err := WriteRecord(dir, liveRecord()); err != nil {
		t.Fatal(err)
	}

	var opened string
	err = Reopen(dir, func(link string) error {
		opened = link

		return nil
	})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if opened != liveURL {
		t.Fatalf("opened %q, want %q", opened, liveURL)
	}
}

func TestReopenFallsBackWithoutAUsableRecord(t *testing.T) {
	for name, prepare := range map[string]func(t *testing.T, dir string){
		"missing": func(*testing.T, string) {},
		"malformed": func(t *testing.T, dir string) {
			t.Helper()
			if err := writeRaw(dir, `{"pid":`); err != nil {
				t.Fatal(err)
			}
		},
		"stale pid": func(t *testing.T, dir string) {
			t.Helper()
			rec := liveRecord()
			rec.PID = 1 << 30
			if err := WriteRecord(dir, rec); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			prepare(t, dir)
			opened := false
			err := Reopen(dir, func(string) error {
				opened = true

				return nil
			})
			if !errors.Is(err, ErrAlreadyRunning) {
				t.Fatalf("reopen = %v, want ErrAlreadyRunning", err)
			}
			if opened {
				t.Fatal("opened a URL from an unusable record")
			}
		})
	}
}

func TestReopenReportsAFailedOpen(t *testing.T) {
	dir := t.TempDir()
	if err := WriteRecord(dir, liveRecord()); err != nil {
		t.Fatal(err)
	}
	want := errors.New("no browser")
	if err := Reopen(dir, func(string) error { return want }); !errors.Is(err, want) {
		t.Fatalf("reopen = %v, want %v", err, want)
	}
}
