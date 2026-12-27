//go:build windows

package main

func mcpTunnelAllowed(s connectionSettings) bool { return s.Protocol == "warp" }
