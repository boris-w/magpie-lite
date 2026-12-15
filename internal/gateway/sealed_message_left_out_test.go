package gateway

// plainTask is a lead's spawn_agent message as Codex hands it to a subagent
// when magpie served the lead: plain text, encrypted_function_args [].
const plainTask = `{"type":"agent_message","author":"/root","recipient":"/root/helper","content":[{"type":"input_text","text":"read the README"}]}`
