package gateway

import (
	"fmt"
)

func user(s string) string { return fmt.Sprintf(`{"role":"user","content":%q}`, s) }
