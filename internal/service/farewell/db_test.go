package farewell

import (
	"database/sql"
	"os"
	"testing"
	"time"

	"gachabot/internal/repository"

	_ "github.com/lib/pq"
)

// TestSnapshotFromDB reads a real database and prints what everyone would be
// sent. Read-only, and skipped unless FAREWELL_TEST_DSN is set — point it at a
// restored copy of production to proofread the whole field before sending:
//
//	FAREWELL_TEST_DSN="postgres://user:pw@localhost:5432/gacha?sslmode=disable" \
//	  go test ./internal/service/farewell/ -run TestSnapshotFromDB -v
func TestSnapshotFromDB(t *testing.T) {
	dsn := os.Getenv("FAREWELL_TEST_DSN")
	if dsn == "" {
		t.Skip("FAREWELL_TEST_DSN not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	d, err := repository.NewPostgresRepo(db).FarewellSnapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	r := Build(d, time.Now())

	t.Log("\n" + SummaryText(r))
	for _, p := range r.Players {
		if p.Active {
			t.Log("\n" + PlayerText(r, p))
		}
	}
	for _, c := range r.Chats {
		t.Log("\n" + ChatText(r, c))
	}
}
