package command

import (
	"net/http"
	"testing"
)

// A create or start names the next command on stderr with the ID the server
// returned, in pretty output only, and says nothing without an ID.
func TestCreateAndStartNameTheNextStep(t *testing.T) {
	twinArgs := []string{"twin", "create", "--name", "Ada"}
	objectiveArgs := []string{"objective", "create", "--title", "Ship it", "--twin", "t_1"}
	loopArgs := []string{"loop", "start", "obj_1", "--twin", "t_1"}
	for name, tc := range map[string]struct {
		args               []string
		body, format, want string
	}{
		"twin": {twinArgs, `{"id":"t_1","domain":"software"}`, "pretty",
			"twin t_1 created; give it an objective with: krk objective create --twin t_1 --title \"<what to achieve>\"\n"},
		"twin in another domain": {twinArgs, `{"id":"t_1","domain":"research"}`, "pretty",
			"twin t_1 created; give it an objective with: krk objective create --twin t_1 --domain research --title \"<what to achieve>\"\n"},
		"objective": {objectiveArgs, `{"id":"obj_1","twin_id":"t_1"}`, "pretty",
			"objective obj_1 created; start a loop on it with: krk loop start obj_1 --twin t_1\n"},
		"loop": {loopArgs, `{"loop_id":"loop_1"}`, "pretty",
			"loop loop_1 started; follow it with: krk loop status loop_1\n"},
		"no ID":        {twinArgs, `{}`, "pretty", ""},
		"json output":  {objectiveArgs, `{"id":"obj_1"}`, "json", ""},
		"quiet output": {loopArgs, `{"loop_id":"loop_1"}`, "quiet", ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, apiURL := startCreateServer(t, http.StatusCreated, tc.body)
			_, stderr, err := runKrkSplit(append([]string{"--api-url", apiURL, "--output", tc.format}, tc.args...)...)
			if err != nil {
				t.Fatal(err)
			}
			if stderr != tc.want {
				t.Errorf("stderr = %q, want %q", stderr, tc.want)
			}
		})
	}
}
