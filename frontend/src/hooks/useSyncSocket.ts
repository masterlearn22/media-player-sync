import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { buildWebSocketUrl, getStoredServerUrl } from '../services/api';
import type { SyncMessage } from '../types/media';

interface UseSyncSocketOptions {
  room: string;
  device: 'desktop' | 'mobile' | 'web';
  enabled?: boolean;
  onMessage?: (msg: SyncMessage) => void;
}

function getOrCreateClientId(device: string): string {
  const key = 'cinevault_client_id';
  const existing = sessionStorage.getItem(key);
  if (existing) return existing;
  const fresh = `${device}-${Math.random().toString(36).slice(2, 8)}`;
  sessionStorage.setItem(key, fresh);
  return fresh;
}

export function useSyncSocket({ room, device, enabled = true, onMessage }: UseSyncSocketOptions) {
  const [connected, setConnected] = useState(false);
  const [peerCount, setPeerCount] = useState(1);
  const wsRef = useRef<WebSocket | null>(null);
  const onMessageRef = useRef(onMessage);
  onMessageRef.current = onMessage;

  const clientId = useMemo(() => getOrCreateClientId(device), [device]);
  const cleanRoom = (room || 'ROOM-101').trim().toUpperCase();

  useEffect(() => {
    const serverUrl = getStoredServerUrl();
    if (!enabled || !serverUrl) {
      setConnected(false);
      return;
    }

    let closedByEffect = false;
    let reconnectTimer: number | undefined;
    let pingTimer: number | undefined;

    const connect = () => {
      if (closedByEffect) return;
      const url = buildWebSocketUrl(cleanRoom, device, clientId);
      const ws = new WebSocket(url);
      wsRef.current = ws;

      ws.onopen = () => {
        setConnected(true);
        pingTimer = window.setInterval(() => {
          if (ws.readyState === WebSocket.OPEN) {
            ws.send(JSON.stringify({ type: 'PING', room: cleanRoom, sender_id: clientId, device }));
          }
        }, 20000);
      };

      ws.onmessage = (ev) => {
        try {
          const msg = JSON.parse(ev.data) as SyncMessage;
          if (msg.type === 'ROOM_INFO' && typeof msg.value === 'number') {
            setPeerCount(Math.max(1, Math.round(msg.value)));
          }
          if (msg.type === 'PONG') return;
          onMessageRef.current?.(msg);
        } catch {
          // ignore malformed ws frames
        }
      };

      ws.onclose = () => {
        setConnected(false);
        if (pingTimer) window.clearInterval(pingTimer);
        if (!closedByEffect) {
          reconnectTimer = window.setTimeout(connect, 2500);
        }
      };

      ws.onerror = () => {
        ws.close();
      };
    };

    connect();

    return () => {
      closedByEffect = true;
      if (pingTimer) window.clearInterval(pingTimer);
      if (reconnectTimer) window.clearTimeout(reconnectTimer);
      wsRef.current?.close();
      wsRef.current = null;
    };
  }, [cleanRoom, device, clientId, enabled]);

  const sendMessage = useCallback(
    (partial: Omit<SyncMessage, 'room' | 'sender_id' | 'device' | 'timestamp'>) => {
      const ws = wsRef.current;
      if (!ws || ws.readyState !== WebSocket.OPEN) return false;
      const payload: SyncMessage = {
        ...partial,
        room: cleanRoom,
        sender_id: clientId,
        device,
        timestamp: Date.now(),
      };
      ws.send(JSON.stringify(payload));
      return true;
    },
    [cleanRoom, clientId, device],
  );

  return {
    room: cleanRoom,
    clientId,
    connected,
    peerCount,
    sendMessage,
  };
}
