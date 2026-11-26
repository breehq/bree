// Spike 0006: a sandbox that runs PostgreSQL and answers over HTTP, to test
// warm snapshots: does a sandbox forked from a tag resume with Postgres running
// and seeded? Throwaway code; see docs/spikes/0006 in the home repo.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
)

const pgdata = "/var/lib/pg/data"

var ready atomic.Bool

// pg runs a command as the postgres user, with real arguments and no shell in between.
func pg(args ...string) (string, error) {
	cmd := exec.Command("su-exec", append([]string{"postgres"}, args...)...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func psql(db, q string) (string, error) { return pg("psql", "-h", "127.0.0.1", "-d", db, "-v", "ON_ERROR_STOP=1", "-tAc", q) }

func sql(q string) (string, error) { return psql("app", q) }

func start() {
	if _, err := os.Stat(pgdata + "/PG_VERSION"); err != nil {
		must(os.MkdirAll(pgdata, 0o700))
		must(exec.Command("chown", "-R", "postgres:postgres", "/var/lib/pg").Run())
		if out, err := pg("initdb", "-D", pgdata, "--auth=trust", "--encoding=UTF8", "--locale=C"); err != nil {
			log.Fatalf("initdb: %v %s", err, out)
		}
	}
	must(os.MkdirAll("/run/postgresql", 0o775))
	must(exec.Command("chown", "postgres:postgres", "/run/postgresql").Run())
	// /dev/shm is small under gVisor; keep dynamic shared memory in files.
	if out, err := pg("pg_ctl", "-D", pgdata, "-l", "/var/lib/pg/log", "-w", "start", "-o",
		"-c listen_addresses=127.0.0.1 -c dynamic_shared_memory_type=mmap"); err != nil {
		log.Fatalf("pg_ctl start: %v %s", err, out)
	}
	if _, err := psql("postgres", "CREATE DATABASE app"); err != nil {
		log.Printf("create app db: %v (exists?)", err)
	}
	if rows := os.Getenv("SEED_ON_START"); rows != "" {
		if d, err := seed(rows); err != nil {
			log.Fatalf("seed: %v", err)
		} else {
			log.Printf("seeded %s rows in %s", rows, d)
		}
	}
	ready.Store(true)
	log.Print("ready")
}

func seed(rows string) (time.Duration, error) {
	t := time.Now()
	if out, err := sql(fmt.Sprintf(`DROP TABLE IF EXISTS items; CREATE TABLE items AS
		SELECT g AS id, md5(g::text) AS payload FROM generate_series(1, %s) g;
		CREATE INDEX ON items (payload);`, rows)); err != nil {
		return 0, fmt.Errorf("%v: %s", err, out)
	}
	// A template copy gives cheap resets inside the workspace.
	psql("postgres", "DROP DATABASE IF EXISTS app_template")
	if out, err := psql("postgres", "CREATE DATABASE app_template TEMPLATE app"); err != nil {
		return 0, fmt.Errorf("%v: %s", err, out)
	}
	sql("CHECKPOINT")
	return time.Since(t), nil
}

func main() {
	go start()
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if !ready.Load() {
			http.Error(w, "starting", 503)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	http.HandleFunc("/seed", func(w http.ResponseWriter, r *http.Request) {
		d, err := seed(r.URL.Query().Get("rows"))
		reply(w, map[string]any{"seconds": d.Seconds(), "error": errString(err)})
	})
	http.HandleFunc("/query", func(w http.ResponseWriter, r *http.Request) {
		count, err := sql("SELECT count(*) FROM items")
		started, _ := sql("SELECT pg_postmaster_start_time()")
		now, _ := sql("SELECT now()")
		reply(w, map[string]any{"count": count, "postmaster_started": started, "now": now, "error": errString(err)})
	})
	http.HandleFunc("/reset", func(w http.ResponseWriter, r *http.Request) {
		t := time.Now()
		psql("postgres", "DROP DATABASE IF EXISTS app WITH (FORCE)")
		_, err := psql("postgres", "CREATE DATABASE app TEMPLATE app_template")
		reply(w, map[string]any{"seconds": time.Since(t).Seconds(), "error": errString(err)})
	})
	log.Fatal(http.ListenAndServe(":80", nil))
}

func reply(w http.ResponseWriter, v any) { w.Header().Set("Content-Type", "application/json"); json.NewEncoder(w).Encode(v) }
func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
