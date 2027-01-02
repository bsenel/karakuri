package command

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
)

func autoCmd() *cobra.Command {
	var domain, kind string
	cmd := &cobra.Command{
		Use:   "auto",
		Short: "Create a watcher twin, start watch mode, and stream events",
		Long: `Create a watcher twin, start watch mode, and stream events.

Each run creates a new twin named "watcher" and a new objective titled
"Autonomous watch", starts a loop for them in watch mode, then prints the
objective's events until Ctrl+C. Ctrl+C ends the stream; the twin and the
objective stay and are shown by 'krk twin list' and 'krk objective list'.
Watching goes on until 'krk objective pause <objective-id>'.`,
		Example: `  krk auto
  krk auto --domain software --kind person`,
		RunE: func(_ *cobra.Command, _ []string) error {
			switch kind {
			case "person", "team", "organization":
			default:
				return fmt.Errorf("invalid --kind %q: use person, team or organization, e.g. `krk auto --kind person`", kind)
			}

			// 1. Create a watcher twin
			twinData, status, err := api.Post("/twins", map[string]string{
				"name":   "watcher",
				"kind":   kind,
				"domain": domain,
			})
			if err != nil {
				return fmt.Errorf("create twin: %w", err)
			}
			// A refusal's body is not a twin: parsed as one it came out as
			// "invalid character ..." and hid the server's reason.
			if status >= http.StatusBadRequest {
				return fmt.Errorf("create twin: %s\nCheck --kind (person, team or organization) and --domain (see `krk domain list`)", refusal(twinData, status))
			}
			var twinResp struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(twinData, &twinResp); err != nil {
				return fmt.Errorf("parse twin response: the server's answer could not be read: %w\n%s; `krk twin list` shows whether the watcher twin was created", err, checkAPIURL)
			}
			fmt.Printf("Watcher twin created: %s\n", twinResp.ID)

			// 2. Create a watch objective
			objData, status, err := api.Post("/objectives", map[string]any{
				"title":       "Autonomous watch",
				"description": "Continuous environment monitoring in watch mode",
				"domain":      domain,
				"twin_id":     twinResp.ID,
			})
			if err != nil {
				return fmt.Errorf("create objective: %w", err)
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("create objective: %s\nThe watcher twin %s was created; check --domain (see `krk domain list`)", refusal(objData, status), twinResp.ID)
			}
			var objResp struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(objData, &objResp); err != nil {
				return fmt.Errorf("parse objective response: the server's answer could not be read: %w\nThe watcher twin %s was created; `krk objective list` shows whether the objective was too. %s", err, twinResp.ID, checkAPIURL)
			}
			fmt.Printf("Watch objective created: %s\n", objResp.ID)

			// 3. Start the loop with watch_mode: true
			loopData, status, err := api.Post("/loops", map[string]any{
				"objective_id": objResp.ID,
				"twin_id":      twinResp.ID,
				"watch_mode":   true,
			})
			if err != nil {
				return fmt.Errorf("start loop: %w", err)
			}
			if status >= http.StatusBadRequest {
				return fmt.Errorf("start loop: %s\nThe twin %s and objective %s were created; `krk objective list` shows them", refusal(loopData, status), twinResp.ID, objResp.ID)
			}
			var loopResp struct {
				LoopID string `json:"loop_id"`
			}
			if err := json.Unmarshal(loopData, &loopResp); err != nil {
				return fmt.Errorf("parse loop response: the server's answer could not be read: %w\nThe twin %s and objective %s were created; `krk objective list` shows them. %s", err, twinResp.ID, objResp.ID, checkAPIURL)
			}
			fmt.Printf("Watch loop started: %s\n", loopResp.LoopID)
			fmt.Printf("Streaming events for objective %s (Ctrl+C to stop)...\n\n", objResp.ID)

			// 4. Stream SSE events from /objectives/<id>/events
			token, err := api.AccessToken()
			if err != nil {
				return err
			}
			return streamSSE(api.BaseURL+"/objectives/"+objResp.ID+"/events", token, objResp.ID)
		},
	}
	cmd.Flags().StringVar(&domain, "domain", "software", "Domain ID for the watcher twin and its objective (see: krk domain list)")
	cmd.Flags().StringVar(&kind, "kind", "team", "Kind of the watcher twin: person|team|organization")
	return cmd
}

// maxEventLine is the longest event line streamSSE reads; bufio's own limit
// of 64 KB is less than one large event.
const maxEventLine = 16 << 20

// streamSSE connects to an SSE endpoint and prints each event to stdout
// until the context is cancelled (Ctrl+C).
func streamSSE(url, token, objectiveID string) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build SSE request: %w", err)
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Cache-Control", "no-cache")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	// Handle Ctrl+C gracefully
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	httpClient := &http.Client{}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("cannot connect to the event stream at %s: %w\nIs the server running? Point the CLI at another one with --api-url", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// The body carries the server's reason; a bare status code does not.
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("event stream at %s returned status %d: %s\nThe objective was created; check it with `krk objective list`", url, resp.StatusCode, strings.TrimSpace(string(body)))
	}

	done := make(chan struct{})
	var scanErr error // read only after done is closed
	go func() {
		defer close(done)
		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(nil, maxEventLine)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data:") {
				data := strings.TrimPrefix(line, "data:")
				data = strings.TrimSpace(data)
				// Pretty-print if JSON, else print raw
				var v any
				if json.Unmarshal([]byte(data), &v) == nil {
					enc := json.NewEncoder(os.Stdout)
					enc.SetIndent("", "  ")
					_ = enc.Encode(v)
				} else {
					fmt.Println(data)
				}
			}
		}
		scanErr = scanner.Err()
	}()

	select {
	case <-sigCh:
		fmt.Println("\n" + streamEndMessage("Interrupted.", objectiveID))
	case <-done:
		if scanErr != nil {
			return fmt.Errorf("event stream broke: %w\n%s", scanErr, streamEndMessage("", objectiveID))
		}
		fmt.Println(streamEndMessage("Event stream closed.", objectiveID))
	}
	return nil
}

// streamEndMessage says what the end of the stream leaves behind: only the
// printing stops, and the objective is watched until it is paused.
func streamEndMessage(cause, objectiveID string) string {
	left := fmt.Sprintf("The stream ended; objective %s stays and is still watched.\nStop watching with: krk objective pause %s", objectiveID, objectiveID)
	if cause == "" {
		return left
	}
	return cause + " " + left
}
