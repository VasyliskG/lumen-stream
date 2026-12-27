package database_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/url"
	"testing"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
)

func TestMigrateTwice(t *testing.T) {
	pool := testenv.Database(t) // the first run
	ctx := context.Background()

	if err := database.Migrate(ctx, pool, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("second run: %v", err)
	}
	var categories int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM categories").Scan(&categories); err != nil {
		t.Fatal(err)
	}
	if categories == 0 {
		t.Error("default categories are missing")
	}
}

// The address answers only some time after the start of the client.
func TestOpenWaitsForServer(t *testing.T) {
	address, err := url.Parse(testenv.Database(t).Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	server := address.Host
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address.Host = listener.Addr().String()
	_ = listener.Close() // the port refuses connections for now

	go func() {
		time.Sleep(500 * time.Millisecond)
		late, err := net.Listen("tcp", address.Host)
		if err != nil {
			t.Error(err)
			return
		}
		t.Cleanup(func() { _ = late.Close() })
		for {
			from, err := late.Accept()
			if err != nil {
				return
			}
			to, err := net.Dial("tcp", server)
			if err != nil {
				_ = from.Close()
				return
			}
			go func() { _, _ = io.Copy(to, from); _ = to.Close() }()
			go func() { _, _ = io.Copy(from, to); _ = from.Close() }()
		}
	}()

	pool, err := database.Open(t.Context(), address.String())
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()
}

func TestOpenDoesNotRepeatRefusal(t *testing.T) {
	address, err := url.Parse(testenv.Database(t).Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	address.Path = "/no-such-database"
	started := time.Now()
	if pool, err := database.Open(t.Context(), address.String()); err == nil {
		pool.Close()
		t.Fatal("error = nil, want an error")
	}
	if took := time.Since(started); took > 5*time.Second {
		t.Errorf("the refusal took %s", took)
	}
}
