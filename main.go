package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"lru-cache/internal/cache"
	"lru-cache/internal/store"
)

// fatal prints a controlled error to stderr and exits non-zero. It never panics.
func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "lru-cache: "+format+"\n", args...)
	os.Exit(1)
}

// reorderFlags moves all "-flag [value]" pairs to the front so that a positional
// argument may safely appear before flags (go's flag stops at the first
// positional). The cache CLI uses no positional arguments after the subcommand,
// but the helper keeps the parser robust.
func reorderFlags(args []string) []string {
	var flags, pos []string
	i := 0
	for i < len(args) {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") && !strings.Contains(a, "=") {
				flags = append(flags, a, args[i+1])
				i += 2
			} else {
				flags = append(flags, a)
				i++
			}
		} else {
			pos = append(pos, a)
			i++
		}
	}
	return append(flags, pos...)
}

func main() {
	if len(os.Args) < 2 {
		fatal("usage: lru-cache <run|serve> [flags]")
	}
	cmd := os.Args[1]
	args := reorderFlags(os.Args[2:])
	switch cmd {
	case "run":
		runInMemory(args)
	case "serve":
		runPersistent(args)
	default:
		fatal("unknown command %q (want run|serve)", cmd)
	}
}

func runInMemory(args []string) {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	cap := fs.Int("cap", 0, "cache capacity (must be > 0)")
	ops := fs.String("ops", "", "comma-separated operations, e.g. put:a:1,get:a,delete:b")
	if err := fs.Parse(args); err != nil {
		fatal("%v", err)
	}
	c, err := cache.New(*cap)
	if err != nil {
		fatal("new cache: %v", err)
	}
	if err := applyOps(c, *ops); err != nil {
		fatal("ops: %v", err)
	}
	fmt.Println("keys:", strings.Join(c.Keys(), ","))
	fmt.Printf("stats: hits=%d misses=%d evictions=%d hit_rate=%.2f\n",
		c.Stats.Hits, c.Stats.Misses, c.Stats.Evictions, c.Stats.HitRate())
}

func runPersistent(args []string) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	cap := fs.Int("cap", 0, "cache capacity (must be > 0)")
	dir := fs.String("dir", "", "data directory for snapshot and WAL")
	ops := fs.String("ops", "", "comma-separated operations")
	checkpoint := fs.Bool("checkpoint", false, "create checkpoint after operations")
	if err := fs.Parse(args); err != nil {
		fatal("%v", err)
	}
	if *dir == "" {
		fatal("serve requires -dir")
	}
	if *cap <= 0 {
		fatal("serve requires -cap > 0")
	}

	s, err := store.Open(*dir, *cap)
	if err != nil {
		fatal("open store: %v", err)
	}
	defer s.Close()

	if s.WasTruncated {
		fmt.Fprintf(os.Stderr, "warning: WAL was truncated, %d records recovered\n", s.WalRecovered)
	} else if s.WalRecovered > 0 {
		fmt.Fprintf(os.Stderr, "info: replayed %d WAL records\n", s.WalRecovered)
	}

	if err := applyStoreOps(s, *ops); err != nil {
		fatal("ops: %v", err)
	}

	if *checkpoint {
		if err := s.Checkpoint(); err != nil {
			fatal("checkpoint: %v", err)
		}
		fmt.Println("checkpoint: ok")
	}

	fmt.Println("keys:", strings.Join(s.Keys(), ","))
	hits, misses, evictions := s.Stats()
	fmt.Printf("stats: hits=%d misses=%d evictions=%d hit_rate=%.2f\n",
		hits, misses, evictions, s.HitRate())
}

// applyOps parses and executes a comma-separated operation list on in-memory cache.
func applyOps(c *cache.LRUCache, ops string) error {
	for _, raw := range strings.Split(ops, ",") {
		op := strings.TrimSpace(raw)
		if op == "" {
			continue
		}
		name, arg, _ := strings.Cut(op, ":")
		switch name {
		case "put":
			key, value, ok := strings.Cut(arg, ":")
			if !ok || key == "" {
				return fmt.Errorf("put requires key:value, got %q", arg)
			}
			c.Put(key, value)
		case "get":
			if arg == "" {
				return fmt.Errorf("get requires a key")
			}
			c.Get(arg)
		case "delete":
			if arg == "" {
				return fmt.Errorf("delete requires a key")
			}
			c.Delete(arg)
		default:
			return fmt.Errorf("unknown operation %q", name)
		}
	}
	return nil
}

// applyStoreOps parses and executes operations on the persistent store.
func applyStoreOps(s *store.Store, ops string) error {
	for _, raw := range strings.Split(ops, ",") {
		op := strings.TrimSpace(raw)
		if op == "" {
			continue
		}
		name, arg, _ := strings.Cut(op, ":")
		switch name {
		case "put":
			key, value, ok := strings.Cut(arg, ":")
			if !ok || key == "" {
				return fmt.Errorf("put requires key:value, got %q", arg)
			}
			if err := s.Put(key, value); err != nil {
				return err
			}
		case "get":
			if arg == "" {
				return fmt.Errorf("get requires a key")
			}
			s.Get(arg)
		case "delete":
			if arg == "" {
				return fmt.Errorf("delete requires a key")
			}
			if err := s.Delete(arg); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown operation %q", name)
		}
	}
	return nil
}
