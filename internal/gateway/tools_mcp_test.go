package gateway

const toolsList = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`

func toolsCall(name, args string) string {
	return `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
}
