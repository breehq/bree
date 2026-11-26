// Spike 0005: compile a small environment (a DAG of steps with declared inputs) to
// BuildKit LLB, build it, push the image and a max-mode cache to zot, and report
// which steps were cached. Throwaway code; see docs/spikes/0005 in the home repo.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/moby/buildkit/client"
	"github.com/moby/buildkit/client/llb"
	"github.com/moby/buildkit/util/progress/progressui"
	"github.com/tonistiigi/fsutil"
	"golang.org/x/sync/errgroup"
)

type step struct {
	name   string
	needs  []string
	inputs []string
	run    string
}

const base = "docker.io/library/alpine:3.22"

func steps(genComment string) []step {
	return []step{
		{name: "tools", run: "apk add --no-cache postgresql17 >/dev/null && pg_ctl --version > /opt/pg-version"},
		{name: "deps", inputs: []string{"package.json"},
			run: "apk add --no-cache jq >/dev/null && mkdir -p /opt && jq -r '.dependencies|keys[]' package.json > /opt/deps.txt && sleep 2"},
		{name: "app", needs: []string{"deps"}, inputs: []string{"src/**"},
			run: "mkdir -p /opt/app && cp -r src/. /opt/app/ && wc -l < /opt/deps.txt > /opt/app/deps-count"},
		{name: "gen", run: "mkdir -p /opt && echo hello > /opt/gen.txt" + genComment},
		{name: "consume", needs: []string{"gen"}, run: "sha256sum /opt/gen.txt > /opt/consumed && sleep 2"},
	}
}

func main() {
	addr := flag.String("addr", "tcp://127.0.0.1:11234", "buildkitd")
	dir := flag.String("dir", "project", "project directory")
	ref := flag.String("ref", "zot.bree-spike.svc:5000/acme/web:latest", "image to push")
	cacheRef := flag.String("cache", "zot.bree-spike.svc:5000/acme/web-cache:buildcache", "registry cache")
	genComment := flag.String("gen-comment", "", "changes gen's definition, not its output")
	contentParents := flag.Bool("content-parents", false, "take parents' layers through a copy, so keys follow their content")
	flag.Parse()

	ctx := context.Background()
	c, err := client.New(ctx, *addr)
	if err != nil {
		log.Fatal(err)
	}

	src := llb.Local("project", llb.SharedKeyHint("acme/web"))
	outputs := map[string]llb.State{}
	baseState := llb.Image(base)
	var order []string
	for _, s := range steps(*genComment) {
		root := baseState
		if len(s.needs) > 0 {
			layers := []llb.State{baseState}
			for _, n := range s.needs {
				parent := outputs[n]
				if *contentParents {
					// A copy's cache key is the checksum of what it copies, not the parent's definition.
					parent = llb.Scratch().File(llb.Copy(parent, "/", "/", &llb.CopyInfo{CopyDirContentsOnly: true}),
						llb.WithCustomName("content of "+n))
				}
				layers = append(layers, parent)
			}
			root = llb.Merge(layers, llb.WithCustomName("needs of "+s.name))
		}
		work := root.File(llb.Mkdir("/work", 0o755, llb.WithParents(true)))
		if len(s.inputs) > 0 {
			inputs := llb.Local("project", llb.SharedKeyHint("acme/web"), llb.IncludePatterns(s.inputs))
			work = work.File(llb.Copy(inputs, "/", "/work/", &llb.CopyInfo{CopyDirContentsOnly: true, AllowWildcard: true, CreateDestPath: true}),
				llb.WithCustomName("inputs of "+s.name))
		}
		after := work.Run(llb.Shlex("sh -c "+quote(s.run)), llb.Dir("/work"), llb.WithCustomName(s.name)).Root()
		// A step's layer is only what it changed, not its inputs or its parents.
		outputs[s.name] = llb.Diff(work, after, llb.WithCustomName("layer of "+s.name))
		order = append(order, s.name)
	}
	_ = src

	layers := []llb.State{baseState}
	for _, n := range order {
		layers = append(layers, outputs[n])
	}
	image := llb.Merge(layers, llb.WithCustomName("environment web"))

	def, err := image.Marshal(ctx, llb.LinuxAmd64)
	if err != nil {
		log.Fatal(err)
	}
	fs, err := fsutil.NewFS(*dir)
	if err != nil {
		log.Fatal(err)
	}

	ch := make(chan *client.SolveStatus)
	started := time.Now()
	cached := map[string]bool{}
	ran := map[string]time.Duration{}
	eg, ectx := errgroup.WithContext(ctx)
	eg.Go(func() error {
		_, err := c.Solve(ectx, def, client.SolveOpt{
			LocalMounts: map[string]fsutil.FS{"project": fs},
			Exports: []client.ExportEntry{{Type: client.ExporterImage, Attrs: map[string]string{
				"name": *ref, "push": "true", "registry.insecure": "true", "oci-mediatypes": "true",
			}}},
			CacheExports: []client.CacheOptionsEntry{{Type: "registry", Attrs: map[string]string{
				"ref": *cacheRef, "mode": "max", "registry.insecure": "true", "image-manifest": "true", "ignore-error": "true",
			}}},
			CacheImports: []client.CacheOptionsEntry{{Type: "registry", Attrs: map[string]string{
				"ref": *cacheRef, "registry.insecure": "true",
			}}},
		}, ch)
		return err
	})
	eg.Go(func() error {
		d, err := progressui.NewDisplay(os.Stderr, progressui.PlainMode)
		if err != nil {
			return err
		}
		watch := make(chan *client.SolveStatus)
		go func() {
			for s := range ch {
				for _, v := range s.Vertexes {
					for _, n := range order {
						if v.Name == n {
							cached[n] = v.Cached
							if v.Completed != nil && v.Started != nil {
								ran[n] = v.Completed.Sub(*v.Started)
							}
						}
					}
				}
				watch <- s
			}
			close(watch)
		}()
		_, err = d.UpdateFrom(ectx, watch)
		return err
	})
	if err := eg.Wait(); err != nil {
		log.Fatal(err)
	}

	names := append([]string(nil), order...)
	sort.Strings(names)
	fmt.Printf("RESULT total=%.1fs", time.Since(started).Seconds())
	for _, n := range names {
		fmt.Printf(" %s=%s", n, map[bool]string{true: "cached", false: fmt.Sprintf("ran(%.1fs)", ran[n].Seconds())}[cached[n]])
	}
	fmt.Println()
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
