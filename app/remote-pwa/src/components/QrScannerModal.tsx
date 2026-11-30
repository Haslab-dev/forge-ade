import jsQR from 'jsqr';
import { useCallback, useEffect, useRef, useState } from 'preact/hooks';
import { parsePairingPayload } from '../lib/auth';
import type { PairingCredentials } from '../lib/types';

interface QrScannerModalProps {
  onScan: (creds: PairingCredentials) => void;
  onClose: () => void;
}

function describeCameraError(err: unknown): string {
  if (err instanceof DOMException) {
    switch (err.name) {
      case 'NotAllowedError':
      case 'PermissionDeniedError':
        return 'Camera permission was denied. Please allow camera access in your browser settings and try again.';
      case 'NotFoundError':
      case 'DevicesNotFoundError':
        return 'No camera was found on this device.';
      case 'NotReadableError':
      case 'TrackStartError':
        return 'Camera is currently in use by another app or tab.';
      case 'OverconstrainedError':
        return 'Could not open a suitable rear camera.';
      case 'SecurityError':
        return 'Camera access requires a secure (HTTPS) connection.';
    }
  }
  if (err instanceof Error && err.message) {
    return err.message;
  }
  return 'Unable to access the camera.';
}

export function QrScannerModal({ onScan, onClose }: QrScannerModalProps) {
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const rafRef = useRef<number | null>(null);
  const handledRef = useRef(false);

  const [status, setStatus] = useState<'starting' | 'scanning' | 'error'>('starting');
  const [error, setError] = useState<string | null>(null);
  const [invalidNotice, setInvalidNotice] = useState<string | null>(null);

  const stopCamera = useCallback(() => {
    if (rafRef.current !== null) {
      cancelAnimationFrame(rafRef.current);
      rafRef.current = null;
    }
    if (streamRef.current) {
      for (const track of streamRef.current.getTracks()) {
        track.stop();
      }
      streamRef.current = null;
    }
    if (videoRef.current) {
      videoRef.current.srcObject = null;
    }
  }, []);

  const handleClose = useCallback(() => {
    stopCamera();
    onClose();
  }, [stopCamera, onClose]);

  useEffect(() => {
    let cancelled = false;
    handledRef.current = false;

    async function startScanner() {
      if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
        setStatus('error');
        setError('Camera access is unavailable. Ensure you are using HTTPS and a supported browser.');
        return;
      }

      try {
        const stream = await navigator.mediaDevices.getUserMedia({
          video: { facingMode: { ideal: 'environment' } },
          audio: false,
        });

        if (cancelled) {
          for (const track of stream.getTracks()) {
            track.stop();
          }
          return;
        }

        streamRef.current = stream;
        const video = videoRef.current;
        if (!video) {
          stopCamera();
          return;
        }

        video.srcObject = stream;
        await video.play();

        if (cancelled) {
          stopCamera();
          return;
        }

        setStatus('scanning');

        if (!canvasRef.current) {
          canvasRef.current = document.createElement('canvas');
        }
        const canvas = canvasRef.current;
        const ctx = canvas.getContext('2d', { willReadFrequently: true });
        if (!ctx) {
          setStatus('error');
          setError('Unable to initialize QR frame processor.');
          stopCamera();
          return;
        }

        const scanFrame = () => {
          if (cancelled || handledRef.current) return;

          const v = videoRef.current;
          if (v && v.readyState >= HTMLMediaElement.HAVE_ENOUGH_DATA && v.videoWidth > 0 && v.videoHeight > 0) {
            const maxDim = 800;
            const scale = Math.min(1, maxDim / Math.max(v.videoWidth, v.videoHeight));
            const width = Math.max(1, Math.floor(v.videoWidth * scale));
            const height = Math.max(1, Math.floor(v.videoHeight * scale));

            if (canvas.width !== width || canvas.height !== height) {
              canvas.width = width;
              canvas.height = height;
            }

            ctx.drawImage(v, 0, 0, width, height);
            const imageData = ctx.getImageData(0, 0, width, height);
            const code = jsQR(imageData.data, width, height);

            if (code && code.data) {
              const creds = parsePairingPayload(code.data);
              if (creds) {
                handledRef.current = true;
                stopCamera();
                onScan(creds);
                return;
              }
              setInvalidNotice('QR code detected, but it is not a valid Forge ADE pairing payload.');
            }
          }

          rafRef.current = requestAnimationFrame(scanFrame);
        };

        rafRef.current = requestAnimationFrame(scanFrame);
      } catch (err) {
        if (!cancelled) {
          setStatus('error');
          setError(describeCameraError(err));
          stopCamera();
        }
      }
    }

    void startScanner();

    return () => {
      cancelled = true;
      stopCamera();
    };
  }, [onScan, stopCamera]);

  return (
    <div class="modal-backdrop" onClick={handleClose}>
      <div
        class="modal-sheet"
        style={{ borderColor: 'var(--border)' }}
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
        aria-label="Scan Pairing QR Code"
      >
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '10px' }}>
          <strong style={{ fontSize: '15px' }}>Scan Pairing QR Code</strong>
          <button type="button" class="btn btn-sm" onClick={handleClose}>
            Close
          </button>
        </div>

        <p style={{ margin: '0 0 10px', fontSize: '12px', color: 'var(--text-muted)' }}>
          Point your camera at the Forge ADE Remote pairing QR code.
        </p>

        {error ? (
          <div class="banner banner-error" style={{ borderRadius: '8px', marginBottom: '12px' }}>
            <span>{error}</span>
          </div>
        ) : (
          <div
            style={{
              position: 'relative',
              width: '100%',
              aspectRatio: '1 / 1',
              maxHeight: '360px',
              background: '#000',
              borderRadius: '10px',
              overflow: 'hidden',
              border: '1px solid var(--border)',
              marginBottom: '10px',
            }}
          >
            <video
              ref={videoRef}
              playsInline
              muted
              autoPlay
              style={{
                width: '100%',
                height: '100%',
                objectFit: 'cover',
                display: 'block',
              }}
            />

            {/* Viewfinder reticle */}
            <div
              style={{
                position: 'absolute',
                inset: '18%',
                border: '2px solid rgba(88, 166, 255, 0.85)',
                borderRadius: '12px',
                boxShadow: '0 0 0 9999px rgba(0, 0, 0, 0.35)',
                pointerEvents: 'none',
              }}
            />

            {status === 'starting' && (
              <div
                style={{
                  position: 'absolute',
                  inset: 0,
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  background: 'rgba(13, 17, 23, 0.72)',
                  color: 'var(--text-muted)',
                  fontSize: '13px',
                }}
              >
                Starting camera...
              </div>
            )}
          </div>
        )}

        {invalidNotice && !error && (
          <div class="banner banner-warn" style={{ borderRadius: '8px', marginBottom: '10px' }}>
            <span>{invalidNotice}</span>
          </div>
        )}

        <button type="button" class="btn" style={{ width: '100%' }} onClick={handleClose}>
          Cancel
        </button>
      </div>
    </div>
  );
}
