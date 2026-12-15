package gateway

// vertexModelLast is Vertex AI's refusal of contents whose last turn is the
// model's, as yycsyu was shown it (Codex compacting on gemini-3.8-flash),
// in the shape of Vertex AI's other 400s (vertexBadSig).
const vertexModelLast = "{\n  \"error\": {\n    \"code\": 400,\n    \"message\": \"Requests ending with a model turn are not supported.\",\n    \"status\": \"INVALID_ARGUMENT\"\n  }\n}\n"
