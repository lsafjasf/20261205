// Command session-export exports AI sessions (messages, citations,
// model versions, tool calls, human edit summaries) with permission
// based redaction, and imports them back with citation remapping.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"sessionexport/internal/export"
	"sessionexport/internal/importer"
	"sessionexport/internal/mockserver"
	"sessionexport/internal/preview"
	"sessionexport/internal/redact"
	"sessionexport/internal/session"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "export":
		err = cmdExport(os.Args[2:])
	case "import":
		err = cmdImport(os.Args[2:])
	case "preview":
		err = cmdPreview(os.Args[2:])
	case "demo":
		err = cmdDemo(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`usage: session-export <command> [flags]

commands:
  export   export a session to redacted JSON snapshots
  import   import a snapshot, writing import_mapping.json
  preview  generate the redaction policy preview HTML page
  demo     run the full flow end to end with a local mock`)
}

func cmdExport(args []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	data := fs.String("data", "data/session_seed.json", "session seed JSON")
	edits := fs.String("edits", "data/human_edit_summaries.json", "human edit summaries JSON")
	out := fs.String("out", "output", "output directory")
	level := fs.String("level", string(redact.LevelInternal), "redaction level: full|internal|public")
	mutate := fs.Bool("mutate", false, "simulate session changes during export")
	if err := fs.Parse(args); err != nil {
		return err
	}

	mock, err := mockserver.New(mockserver.DefaultModels)
	if err != nil {
		return err
	}
	defer mock.Close()

	s, err := export.LoadSession(*data)
	if err != nil {
		return err
	}
	store := session.NewStore(s)
	var hooks []func()
	if *mutate {
		// Each hook mutates the session right after a snapshot is taken,
		// forcing the exporter to emit another snapshot.
		for i := 1; i <= 3; i++ {
			n := i
			hooks = append(hooks, func() {
				store.AddMessage(session.Message{
					ID:      fmt.Sprintf("msg-live-%d", n),
					Role:    "user",
					Content: fmt.Sprintf("导出期间追加的第 %d 条消息", n),
				})
			})
		}
	}

	res, err := export.Run(store, mock.URL(), redact.Level(*level), *edits, *out, hooks...)
	if err != nil {
		return err
	}
	fmt.Printf("exported %d snapshot(s) at store version %d (level=%s):\n",
		len(res.Files), res.FinalVersion, *level)
	for _, f := range res.Files {
		fmt.Println("  " + f)
	}
	return nil
}

func cmdImport(args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	bundle := fs.String("bundle", "output/snapshot-1.json", "exported snapshot to import")
	out := fs.String("out", "output/import", "output directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	res, err := importer.Run(*bundle, *out)
	if err != nil {
		return err
	}
	fmt.Printf("imported %d messages, %d citation links\n",
		len(res.Session.Messages), len(res.Mapping.CitationSources))
	fmt.Println("  session: " + res.SessionFile)
	fmt.Println("  mapping: " + res.MappingFile)
	return nil
}

func cmdPreview(args []string) error {
	fs := flag.NewFlagSet("preview", flag.ContinueOnError)
	out := fs.String("out", "output/redaction_preview.html", "preview HTML path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := preview.Render(*out); err != nil {
		return err
	}
	fmt.Println("preview written: " + *out)
	return nil
}

func cmdDemo(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	level := fs.String("level", string(redact.LevelInternal), "redaction level")
	if err := fs.Parse(args); err != nil {
		return err
	}
	steps := []struct {
		name string
		run  func() error
	}{
		{"export (with concurrent changes)", func() error {
			return cmdExport([]string{"-level", *level, "-mutate"})
		}},
		{"import latest snapshot", func() error {
			return cmdImport([]string{"-bundle", latestSnapshot("output")})
		}},
		{"redaction preview", func() error {
			return cmdPreview(nil)
		}},
	}
	for _, st := range steps {
		fmt.Printf("== %s ==\n", st.name)
		if err := st.run(); err != nil {
			return err
		}
	}
	return nil
}

func latestSnapshot(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return dir + "/snapshot-1.json"
	}
	last := ""
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, "snapshot-") ||
			!strings.HasSuffix(name, ".json") {
			continue
		}
		if name > last {
			last = name
		}
	}
	if last == "" {
		return dir + "/snapshot-1.json"
	}
	return dir + "/" + last
}
