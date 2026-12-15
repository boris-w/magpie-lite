package gateway

// commandCodeInputRefusal is Command Code's answer, byte for byte as #5181
// and #5259 quote it, to a Responses request with an input item other than
// a message, a function call, its output or reasoning.
const commandCodeInputRefusal = `{"error":{"message":"input items may be messages, function calls, function call outputs and reasoning. Item references need stored responses, which are not kept.","type":"invalid_request_error","param":"input","code":"unsupported_input_item"}}`
