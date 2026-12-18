package mcp

// Response body caps for buffered MCP JSON exchanges. MCP tool results may
// carry sizable text/content payloads, so the tool/list cap is generous while
// remaining finite; the OAuth2 client-credentials token endpoint only returns
// a compact JSON token envelope. These caps do not apply to any future
// streaming/SSE transport, which must keep incremental parsing.
const (
	maxMCPToolResponseBodyBytes  int64 = 8 << 20
	maxMCPTokenResponseBodyBytes int64 = 1 << 20
)
