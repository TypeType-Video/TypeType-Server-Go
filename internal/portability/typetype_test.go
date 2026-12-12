package portability

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHiddenVideosSurviveTheTypeTypeArchive(t *testing.T) {
	dir := t.TempDir()
	spool := func(records ...*Record) *Spool {
		s, err := CreateSpool(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Delete)
		for _, r := range records {
			if fresh, err := s.Write(r); err != nil || !fresh {
				t.Fatalf("%s %s: fresh %v, %v", r.Value, r.Metadata, fresh, err)
			}
		}
		return s
	}
	const url = "https://www.youtube.com/watch?v=aaaaaaaaaaa"
	from := spool(
		&Record{Type: TypeContentFilter, Kind: "hiddenVideo", Value: url, Metadata: []byte(`{"place":"continue"}`), CreatedAt: 1},
		&Record{Type: TypeContentFilter, Kind: "hiddenVideo", Value: url, Metadata: []byte(`{"place":"subscriptions"}`), CreatedAt: 2},
		&Record{Type: TypeContentFilter, Kind: "blockedVideo", Value: url, CreatedAt: 3},
	)
	var out bytes.Buffer
	if err := (typeTypeAdapter{}).Encode(from, &out, []Category{ContentFilters}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "backup.json")
	if err := os.WriteFile(path, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := NewInput(path, "backup.json", "application/json")
	if err != nil {
		t.Fatal(err)
	}
	back := spool()
	if err := (typeTypeAdapter{}).Decode(in, back); err != nil {
		t.Fatal(err)
	}
	var got []string
	if err := back.ForEach(ContentFilters, func(r *Record) error {
		got = append(got, r.Kind+string(r.Metadata)+strings.Repeat("+", int(r.CreatedAt)))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	want := `blockedVideo+++ hiddenVideo{"place":"continue"}+ hiddenVideo{"place":"subscriptions"}++`
	if strings.Join(got, " ") != want {
		t.Fatalf("got %s", strings.Join(got, " "))
	}
}
