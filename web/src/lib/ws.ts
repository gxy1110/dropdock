import { useEffect, useRef } from 'react';
import { getAdminToken, getWebSocketUrl } from './api';

export interface ServerWSEvent {
  type: string;
  payload: unknown;
}

/**
 * Maintains an auto-reconnecting WebSocket subscription to /api/ws for real-time
 * offline download progress & OpenList cloud transfer events.
 */
export function useServerEvents(onEvent: (evt: ServerWSEvent) => void, enabled = true) {
  const handlerRef = useRef(onEvent);
  handlerRef.current = onEvent;

  useEffect(() => {
    if (!enabled || !getAdminToken()) return;

    let ws: WebSocket | null = null;
    let closed = false;
    let retryTimer: number | null = null;

    const connect = () => {
      if (closed || !getAdminToken()) return;
      try {
        ws = new WebSocket(getWebSocketUrl());
        ws.onmessage = (e) => {
          try {
            const parsed = JSON.parse(e.data) as ServerWSEvent;
            if (parsed && typeof parsed.type === 'string') {
              handlerRef.current(parsed);
            }
          } catch {
            // ignore malformed frame
          }
        };
        ws.onclose = () => {
          if (!closed) {
            retryTimer = window.setTimeout(connect, 3000);
          }
        };
        ws.onerror = () => {
          ws?.close();
        };
      } catch {
        if (!closed) {
          retryTimer = window.setTimeout(connect, 4000);
        }
      }
    };

    connect();
    return () => {
      closed = true;
      if (retryTimer !== null) window.clearTimeout(retryTimer);
      ws?.close();
    };
  }, [enabled]);
}
