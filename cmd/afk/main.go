package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/owenewans/afk/internal/client"
	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/proto"
	"github.com/owenewans/afk/internal/rpc"
	"github.com/owenewans/afk/internal/tui"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "compact":
			fatalIf(compact(os.Args[2:]))
			return
		case "gui":
			fatalIf(window())
			return
		case "web":
			fatalIf(web(os.Args[2:]))
			return
		case "acp":
			fatalIf(runACP(os.Args[2:]))
			return
		}
	}
	var (
		prompt  = flag.String("p", "", "run one prompt headless and print the final answer")
		model   = flag.String("model", "", "provider/model for a new headless session")
		session = flag.String("session", "", "continue this session id in headless mode")
	)
	flag.Parse()

	paths := config.NewPaths()
	cfg, err := config.Load(paths)
	fatalIf(err)

	if *prompt != "" {
		fatalIf(headless(paths, cfg, *prompt, *model, *session))
		return
	}

	m := tui.New(tui.Options{Paths: paths, Config: cfg})
	_, err = tea.NewProgram(m).Run()
	fatalIf(err)
}

func fatalIf(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "afk:", err)
		os.Exit(1)
	}
}

// compact is what the model runs through bash to shrink its own context:
//
//	afk compact --summary FILE|- [--keep N]
func compact(args []string) error {
	fs := flag.NewFlagSet("compact", flag.ExitOnError)
	summary := fs.String("summary", "", "file with your summary of the earlier conversation, or - for stdin")
	keep := fs.Int("keep", 4, "how many of the latest turns stay unchanged")
	fs.Parse(args)
	sock, id := os.Getenv("AFK_SOCK"), os.Getenv("AFK_SESSION")
	if sock == "" || id == "" {
		return fmt.Errorf("compact only works inside an afk session (AFK_SOCK and AFK_SESSION are not set)")
	}
	if *summary == "" {
		return fmt.Errorf("--summary FILE is required")
	}
	var b []byte
	var err error
	if *summary == "-" {
		b, err = io.ReadAll(os.Stdin)
	} else {
		b, err = os.ReadFile(*summary)
	}
	if err != nil {
		return err
	}
	c, err := rpc.Dial(sock)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.Call(context.Background(), proto.MCompact, proto.CompactParams{ID: id, Summary: strings.TrimSpace(string(b)), Keep: *keep}, nil); err != nil {
		return err
	}
	fmt.Printf("compaction accepted: older turns are replaced by your summary after this command; the last %d turns stay.\n", *keep)
	return nil
}

// headless runs a single prompt to completion: activity on stderr, the final
// answer on stdout.
func headless(paths config.Paths, cfg config.Config, prompt, model, session string) error {
	c, err := client.Connect(paths, true) // a headless run always starts afkd if needed
	if err != nil {
		return err
	}
	defer c.Close()
	ctx := context.Background()

	id := session
	if id == "" {
		np := proto.NewParams{}
		if model != "" {
			var ok bool
			if np.Provider, np.Model, ok = strings.Cut(model, "/"); !ok {
				return fmt.Errorf("--model must be provider/model")
			}
		}
		wd, _ := os.Getwd()
		np.Workdir = wd
		var info proto.SessionInfo
		if err := c.Call(ctx, proto.MSessionNew, np, &info); err != nil {
			return err
		}
		id = info.ID
	}
	var res proto.AttachResult
	if err := c.Call(ctx, proto.MSessionAttach, proto.IDParams{ID: id}, &res); err != nil {
		return err
	}
	if err := c.Call(ctx, proto.MSend, proto.SendParams{ID: id, Text: prompt}, nil); err != nil {
		return err
	}

	var final strings.Builder
	var failure string
	for {
		select {
		case m := <-c.Notifications():
			if m.Method != proto.NEvent {
				continue
			}
			var n proto.EventNote
			json.Unmarshal(m.Params, &n)
			e := n.Event
			switch e.Type {
			case "tool":
				var a struct{ Command string }
				json.Unmarshal([]byte(e.Text), &a)
				fmt.Fprintf(os.Stderr, "$ %s\n", firstLine(a.Command))
			case "text":
				final.WriteString(e.Text)
			case "tool_result":
				final.Reset() // text before a tool call is narration, not the answer
			case "error":
				failure = e.Text
			case "idle":
				fmt.Fprintf(os.Stderr, "session %s  %.2f$  %d%% context\n", id, e.Meter.Cost, e.Meter.Pct())
				if failure != "" {
					return fmt.Errorf("%s", failure)
				}
				fmt.Println(strings.TrimSpace(final.String()))
				return nil
			}
		case <-c.Closed():
			return fmt.Errorf("connection to afkd lost")
		case <-time.After(24 * time.Hour):
			return fmt.Errorf("timed out")
		}
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}
