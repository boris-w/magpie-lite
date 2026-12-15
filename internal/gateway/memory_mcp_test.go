package gateway

import (
	"encoding/json"
)

func tool(body string) string {
	var m struct{ Params struct{ Name string } }
	json.Unmarshal([]byte(body), &m)
	return m.Params.Name
}
