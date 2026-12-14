package instance

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const liveURL = "http://127.0.0.1:18749/research/reopen#secret"

func liveRecord() Record {
	return Record{PID: os.Getpid(), URL: liveURL, StartedAt: time.Now().UTC()}
}

func writeRaw(dir, data string) error {
	return os.WriteFile(filepath.Join(dir, RecordFile), []byte(data), 0o600)
}

func TestRecordRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := liveRecord()
	if err := WriteRecord(dir, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadRecord(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.PID != want.PID || got.URL != want.URL || !got.StartedAt.Equal(want.StartedAt) {
		t.Fatalf("record = %+v, want %+v", got, want)
	}
	if err := RemoveRecord(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRecord(dir); !errors.Is(err, ErrNoRecord) {
		t.Fatalf("read after remove = %v, want ErrNoRecord", err)
	}
	if err := RemoveRecord(dir); err != nil {
		t.Fatalf("removing a missing record: %v", err)
	}
}

func TestRecordRejectsMalformedJSON(t *testing.T) {
	dir := t.TempDir()
	if err := writeRaw(dir, `{"pid":`); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRecord(dir); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("read = %v, want ErrInvalidRecord", err)
	}
}

func TestRecordRejectsMissingFields(t *testing.T) {
	for name, rec := range map[string]Record{
		"no pid":        {URL: liveURL, StartedAt: time.Now()},
		"no url":        {PID: os.Getpid(), StartedAt: time.Now()},
		"no started at": {PID: os.Getpid(), URL: liveURL},
		"empty":         {},
	} {
		t.Run(name, func(t *testing.T) {
			if err := rec.validate(func(int) bool { return true }); !errors.Is(err, ErrInvalidRecord) {
				t.Fatalf("validate = %v, want ErrInvalidRecord", err)
			}
		})
	}
}

func TestRecordRejectsUnusableURLs(t *testing.T) {
	for name, link := range map[string]string{
		"not a url":      "://",
		"https":          "https://127.0.0.1:18749/research/reopen#secret",
		"remote host":    "http://192.0.2.1:18749/research/reopen#secret",
		"no port":        "http://127.0.0.1/research/reopen#secret",
		"bad port":       "http://127.0.0.1:0/research/reopen#secret",
		"padded port":    "http://127.0.0.1:018749/research/reopen#secret",
		"no path":        "http://127.0.0.1:18749#secret",
		"userinfo":       "http://user@127.0.0.1:18749/research/reopen#secret",
		"missing scheme": "127.0.0.1:18749/research/reopen#secret",
	} {
		t.Run(name, func(t *testing.T) {
			rec := liveRecord()
			rec.URL = link
			if err := rec.validate(func(int) bool { return true }); !errors.Is(err, ErrInvalidRecord) {
				t.Fatalf("validate = %v, want ErrInvalidRecord", err)
			}
		})
	}
}

func TestRecordRejectsStalePID(t *testing.T) {
	rec := liveRecord()
	if err := rec.validate(func(int) bool { return false }); !errors.Is(err, ErrStaleRecord) {
		t.Fatalf("validate = %v, want ErrStaleRecord", err)
	}
	rec.PID = 1 << 30 // above every platform's PID range
	if err := rec.Validate(); !errors.Is(err, ErrStaleRecord) {
		t.Fatalf("validate dead pid = %v, want ErrStaleRecord", err)
	}
}

func TestRecordAcceptsLiveProcess(t *testing.T) {
	if err := liveRecord().Validate(); err != nil {
		t.Fatalf("validate live record: %v", err)
	}
}
