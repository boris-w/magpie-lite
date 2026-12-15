package gateway

// What OpenCode Go answered AlanWu-lab on 2026-12-01 (plugins#1818), the
// messages as magpie's app.log has them, in the envelope Zen's 410 for a
// deprecated model has (zenDeprecated). The 400's envelope type and the
// URL the reporter's log elides ("...") are assumed: the log carries the
// message alone.
const (
	goHungergDeprecated = `{"type":"error","error":{"type":"ModelDeprecated","message":"Model hungerg-free has been deprecated. Use step-5 instead."}}`
	goHy4NotIncluded    = `{"type":"error","error":{"type":"ModelError","message":"Model hy4-flash-free isn't included in OpenCode Go. See the models it includes at ..."}}`
)
