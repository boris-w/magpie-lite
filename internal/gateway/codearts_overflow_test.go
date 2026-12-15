package gateway

import (
	"testing"
)

// codeArtsTooLong is the codearts plugin's answer to a prompt past the
// model's input (鸭神0.0 on Discord, DeepSeek Harness on
// codearts/deepseek-v4.1-flash-1017): Huawei's words as the reporter's
// agent showed them, after the provider's name, with its InferHub code.
const codeArtsTooLong = `{"error":{"message":"Bad request,Prompt length exceeds: the prompt length 1614992 must less than the maximum input length 1044480 (InferHub.ModelArts.81001.400)","type":"upstream_error","code":"InferHub.ModelArts.81001.400"}}`

// CodeArts' two ways of saying the prompt is past the model's input are an
// overflow, which the agent compacts on, and no account's fault; a length
// that isn't the prompt's is neither.
func TestCodeArtsPromptLengthIsAnOverflow(t *testing.T) {
	for _, msg := range []string{
		"CodeArts: Bad request,Prompt length exceeds: the prompt length 1614992 must less than the maximum input length 1044480 (InferHub.ModelArts.81001.400)",
		codeArtsTooLong,
		// #7495, the same 400 to Codex
		"CodeArts: input token limit is 1048576 (InferHub.ModelArts.81001.400)",
		`{"error":{"message":"input token limit is 1048576 (InferHub.ModelArts.81001.400)","type":"upstream_error","code":"InferHub.ModelArts.81001.400"}}`,
	} {
		if !tooLong(400, msg) || !overflowed(400, []byte(msg)) {
			t.Errorf("%q isn't taken for a conversation too long", msg)
		}
		if retryable(400, []byte(msg)) {
			t.Errorf("%q is asked of another account", msg)
		}
		if f := failure(400, []byte(msg)); f != failOther {
			t.Errorf("%q is a %s failure", msg, f)
		}
	}
	for _, msg := range []string{
		"Bad request,the output length 70000 must less than the maximum output length 65536 (InferHub.ModelArts.81001.400)",
		"Bad request,tool name length 80 must less than the maximum length 64",
		"the prompt length 1614992 must less than the maximum input length 1044480, please wait",
		"title length 300 exceeds the maximum input length 256",
		"max_tokens: the prompt length 2000 must less than the maximum input length 1000 minus max_tokens",
		"your daily input token limit is 1000000, reached for today",
	} {
		if tooLong(400, msg) {
			t.Errorf("%q taken for a conversation too long", msg)
		}
	}
}
