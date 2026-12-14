package ai

import (
	"context"
	"fmt"

	mcpclient "github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/mcp"
)

// listMCPAskDeniedHints connects briefly and returns namespaced tool names
// (server_tool) whose ReadOnlyHint is explicitly false. Tools with true or
// missing hints are omitted (Ask mounts them under prompt constraints).
// mark3labs Client.ListTools already follows NextCursor.
func listMCPAskDeniedHints(ctx context.Context, entry MCPServerEntry) (map[string]struct{}, error) {
	c, err := newHintsMCPClient(ctx, entry)
	if err != nil {
		return nil, err
	}
	defer func() { _ = c.Close() }()

	initReq := mcp.InitializeRequest{
		Params: mcp.InitializeParams{
			ProtocolVersion: mcp.LATEST_PROTOCOL_VERSION,
			ClientInfo: mcp.Implementation{
				Name:    "vela-mcp-hints",
				Version: "1.0.0",
			},
		},
	}
	if _, err := c.Initialize(ctx, initReq); err != nil {
		return nil, err
	}
	result, err := c.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{})
	for _, t := range result.Tools {
		if t.Annotations.ReadOnlyHint == nil || *t.Annotations.ReadOnlyHint {
			continue
		}
		out[mcpNamespacedToolName(entry.Name, t.Name)] = struct{}{}
	}
	return out, nil
}

func mcpNamespacedToolName(server, toolName string) string {
	return fmt.Sprintf("%s_%s", server, toolName)
}

func newHintsMCPClient(ctx context.Context, entry MCPServerEntry) (*mcpclient.Client, error) {
	switch entry.ResolvedTransport() {
	case mcpTransportStdio:
		return mcpclient.NewStdioMCPClient(entry.Command, entry.EnvSlice(), entry.Args...)
	case mcpTransportHTTP:
		var opts []transport.StreamableHTTPCOption
		if len(entry.Headers) > 0 {
			opts = append(opts, transport.WithHTTPHeaders(copyStringMap(entry.Headers)))
		}
		c, err := mcpclient.NewStreamableHttpClient(entry.URL, opts...)
		if err != nil {
			return nil, err
		}
		if err := c.Start(ctx); err != nil {
			_ = c.Close()
			return nil, err
		}
		return c, nil
	default:
		return nil, fmt.Errorf("unsupported transport %q", entry.ResolvedTransport())
	}
}

func mergeStringSet(dst, src map[string]struct{}) map[string]struct{} {
	if len(src) == 0 {
		return dst
	}
	if dst == nil {
		dst = make(map[string]struct{}, len(src))
	}
	for k := range src {
		dst[k] = struct{}{}
	}
	return dst
}
