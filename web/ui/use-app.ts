import { App, PostMessageTransport } from "@modelcontextprotocol/ext-apps";
import { useEffect, useState } from "react";

/** Connects to the MCP Apps host once; the result is null until it answers. */
export function useApp(appInfo: { name: string; version: string }): { app: App | null; error: Error | null } {
  const [app, setApp] = useState<App | null>(null);
  const [error, setError] = useState<Error | null>(null);

  useEffect(() => {
    let mounted = true;
    (async () => {
      try {
        const next = new App(appInfo, {});
        await next.connect(new PostMessageTransport(window.parent, window.parent));
        if (mounted) setApp(next);
      } catch (err) {
        if (mounted) setError(err instanceof Error ? err : new Error("Failed to connect"));
      }
    })();
    return () => { mounted = false; };
  }, []);

  return { app, error };
}
