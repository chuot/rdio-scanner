// The MCP Server section's settings: whether the server's assistant surface
// answers, and the key the administrator signs with at /mcp.

// The section cannot be saved keyless: the server refuses a save that carries no
// admin key, so the working copy holds none while the key is empty, and the save
// bar holds the save until the field carries a key again.
export function mcpSettingsInvalid(settings) {
  return !settings?.adminKey;
}
