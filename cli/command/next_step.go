package command

import "encoding/json"

// createdIDs is what a create or start response says about what was made, as
// far as the next command to type needs it.
type createdIDs struct {
	ID     string `json:"id"`
	LoopID string `json:"loop_id"`
	TwinID string `json:"twin_id"`
	Domain string `json:"domain"`
}

// created reads those fields. A body that cannot be read leaves them empty, so
// no next step is printed with a made-up ID.
func created(data []byte) createdIDs {
	var r createdIDs
	if json.Unmarshal(data, &r) != nil {
		return createdIDs{}
	}
	return r
}
