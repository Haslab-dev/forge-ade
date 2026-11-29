import { useEffect, useRef, useState } from 'preact/hooks';
import { fetchPetSpriteUrl, updatePetConfig } from '../lib/api';
import type { PairingCredentials, PetConfig, Role } from '../lib/types';

interface PetWidgetProps {
  creds: PairingCredentials;
  pet: PetConfig | null;
  role: Role;
  mobile: boolean;
  isStreaming: boolean;
  onUpdatePet: (next: PetConfig) => void;
}

const BUBBLES_IDLE = ['Ready when you are!', 'Gomu gomu no… code!', 'Ship it!', 'Looking good~'];
const BUBBLES_WORK = ['Coding hard…', 'Thinking…', 'On it!'];

export function PetWidget({
  creds,
  pet,
  role,
  mobile,
  isStreaming,
  onUpdatePet,
}: PetWidgetProps) {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const imgRef = useRef<HTMLImageElement | null>(null);
  const [spriteReady, setSpriteReady] = useState(false);
  const [bubble, setBubble] = useState<string | null>(null);
  const [pos, setPos] = useState<{ right: number; bottom: number }>({
    right: pet?.offsetRight ?? 32,
    bottom: pet?.offsetBottom ?? 68,
  });
  const dragRef = useRef<{
    startX: number;
    startY: number;
    origRight: number;
    origBottom: number;
    moved: boolean;
  } | null>(null);

  useEffect(() => {
    if (pet) {
      setPos({ right: pet.offsetRight || 32, bottom: pet.offsetBottom || 68 });
    }
  }, [pet?.offsetRight, pet?.offsetBottom]);

  useEffect(() => {
    if (!pet?.showPet || !pet.hasSprite) {
      setSpriteReady(false);
      return;
    }
    let cancelled = false;
    let objUrl: string | null = null;
    fetchPetSpriteUrl(creds, pet.petId).then((url) => {
      if (cancelled || !url) return;
      objUrl = url;
      const img = new Image();
      img.onload = () => {
        if (!cancelled) {
          imgRef.current = img;
          setSpriteReady(true);
        }
      };
      img.src = url;
    });
    return () => {
      cancelled = true;
      if (objUrl) URL.revokeObjectURL(objUrl);
    };
  }, [creds, pet?.showPet, pet?.hasSprite, pet?.petId]);

  // Animate sprite frames at pet.fps
  useEffect(() => {
    if (!spriteReady || !pet?.frames?.length || !canvasRef.current || !imgRef.current) return;
    const frames = pet.frames;
    const rows = Array.from(new Set(frames.map((f) => f.row)));
    // Use row 1 (working/coding) when streaming if available, else row 0 (idle)
    const targetRow = isStreaming && rows.length > 1 ? rows[1] : rows[0];
    const rowFrames = frames.filter((f) => f.row === targetRow);
    const activeFrames = rowFrames.length > 0 ? rowFrames : frames;

    let idx = 0;
    const fps = Math.max(4, Math.min(24, pet.fps || 10));
    const draw = () => {
      const cv = canvasRef.current;
      const img = imgRef.current;
      if (!cv || !img) return;
      const ctx = cv.getContext('2d');
      if (!ctx) return;
      const f = activeFrames[idx % activeFrames.length];
      ctx.clearRect(0, 0, cv.width, cv.height);
      ctx.drawImage(img, f.x, f.y, f.w, f.h, 0, 0, cv.width, cv.height);
      idx = (idx + 1) % activeFrames.length;
    };
    draw();
    const timer = window.setInterval(draw, Math.round(1000 / fps));
    return () => window.clearInterval(timer);
  }, [spriteReady, pet?.frames, pet?.fps, isStreaming]);

  // Dragging in desktop mode
  useEffect(() => {
    if (mobile) return;
    const onMove = (e: MouseEvent) => {
      if (!dragRef.current) return;
      const dx = e.clientX - dragRef.current.startX;
      const dy = e.clientY - dragRef.current.startY;
      if (Math.abs(dx) > 3 || Math.abs(dy) > 3) {
        dragRef.current.moved = true;
      }
      setPos({
        right: Math.max(8, Math.min(window.innerWidth - 100, dragRef.current.origRight - dx)),
        bottom: Math.max(8, Math.min(window.innerHeight - 100, dragRef.current.origBottom - dy)),
      });
    };
    const onUp = () => {
      if (!dragRef.current) return;
      const wasMoved = dragRef.current.moved;
      dragRef.current = null;
      if (wasMoved && role === 'full_control') {
        setPos((cur) => {
          void updatePetConfig(creds, { offsetRight: cur.right, offsetBottom: cur.bottom })
            .then(onUpdatePet)
            .catch(() => {});
          return cur;
        });
      }
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
    return () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
  }, [mobile, role, creds, onUpdatePet]);

  if (!pet?.showPet || !pet.hasSprite || !spriteReady) {
    return null;
  }

  const displaySize = mobile ? 48 : Math.max(64, Math.min(180, pet.size || 104));

  const triggerBubble = () => {
    const pool = isStreaming ? BUBBLES_WORK : BUBBLES_IDLE;
    const text = pool[Math.floor(Math.random() * pool.length)];
    setBubble(text);
    window.setTimeout(() => setBubble(null), 2200);
  };

  const style = mobile
    ? {
        position: 'fixed' as const,
        bottom: 'calc(env(safe-area-inset-bottom) + 116px)',
        left: '10px',
        zIndex: 35,
        cursor: 'pointer',
        userSelect: 'none' as const,
      }
    : {
        position: 'fixed' as const,
        right: `${pos.right}px`,
        bottom: `${pos.bottom}px`,
        zIndex: 35,
        cursor: 'grab',
        userSelect: 'none' as const,
      };

  return (
    <div
      style={style}
      title={`${pet.displayName || pet.petId}${mobile ? '' : ' (drag to move)'}`}
      onMouseDown={(e) => {
        if (mobile) return;
        dragRef.current = {
          startX: e.clientX,
          startY: e.clientY,
          origRight: pos.right,
          origBottom: pos.bottom,
          moved: false,
        };
      }}
      onClick={() => {
        if (dragRef.current?.moved) return;
        triggerBubble();
      }}
    >
      {bubble && (
        <div
          style={{
            position: 'absolute',
            ...(mobile ? { bottom: `${displaySize + 4}px`, left: 0 } : { bottom: `${displaySize + 4}px`, right: 0 }),
            padding: '4px 9px',
            borderRadius: '10px',
            background: 'var(--surface-overlay)',
            border: '1px solid var(--border)',
            color: 'var(--text)',
            fontSize: '11px',
            whiteSpace: 'nowrap',
            boxShadow: '0 4px 12px rgba(0,0,0,0.35)',
            pointerEvents: 'none',
          }}
        >
          {bubble}
        </div>
      )}
      <canvas
        ref={canvasRef}
        width={displaySize * 2}
        height={displaySize * 2}
        style={{
          width: `${displaySize}px`,
          height: `${displaySize}px`,
          display: 'block',
          filter: 'drop-shadow(0 4px 10px rgba(0,0,0,0.35))',
        }}
      />
    </div>
  );
}
