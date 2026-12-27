//go:build !windows

package main

// Linux can route the named MCP gateways through any selected connection.
func mcpTunnelAllowed(s connectionSettings) bool { return true }
