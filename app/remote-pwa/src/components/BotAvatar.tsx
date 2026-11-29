import { useEffect, useState } from 'preact/hooks';
import { fetchBotAvatarUrl } from '../lib/api';
import type { PairingCredentials } from '../lib/types';

interface BotAvatarProps {
  creds: PairingCredentials;
  avatar?: string;
  name: string;
  size?: number;
  radius?: number;
}

export function BotAvatar({ creds, avatar, name, size = 24, radius = 6 }: BotAvatarProps) {
  const [url, setUrl] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    fetchBotAvatarUrl(creds, avatar || '').then((u) => {
      if (!cancelled && u) setUrl(u);
    });
    return () => {
      cancelled = true;
    };
  }, [creds, avatar]);

  if (url) {
    return (
      <img
        src={url}
        alt={name}
        style={{
          width: `${size}px`,
          height: `${size}px`,
          borderRadius: `${radius}px`,
          objectFit: 'cover',
          flexShrink: 0,
        }}
      />
    );
  }

  return (
    <span
      class="dt-bot-avatar"
      style={{ width: `${size}px`, height: `${size}px`, borderRadius: `${radius}px` }}
    >
      {(name || 'B').charAt(0).toUpperCase()}
    </span>
  );
}
