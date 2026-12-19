// Package voice parses spoken transcript auto-send commands ("sudah", "kirim",
// "enter") and provides a lightweight zero-CGO macOS dictation controller.
package voice

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"sync"
)

// ParseAutoSend checks whether raw speech ends with a send trigger word
// ("sudah", "kirim", or "enter", case-insensitive, ignoring trailing punctuation).
// It returns the cleaned prompt text and true when the caller should auto-submit.
func ParseAutoSend(raw string) (cleaned string, shouldSend bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	trimmedNoPunct := strings.TrimRight(trimmed, ".,!?;: ")
	lower := strings.ToLower(trimmedNoPunct)
	for _, trigger := range []string{" sudah", " kirim", " enter"} {
		if strings.HasSuffix(lower, trigger) {
			cut := len(trimmedNoPunct) - len(trigger)
			return strings.TrimSpace(strings.TrimRight(trimmedNoPunct[:cut], ".,!?;: ")), true
		}
	}
	if lower == "sudah" || lower == "kirim" || lower == "enter" {
		return "", true
	}
	return trimmed, false
}

// Recorder manages a single live OS voice-to-text capture session.
type Recorder struct {
	mu      sync.Mutex
	active  bool
	cancel  context.CancelFunc
	onText  func(text string, final bool)
	onError func(err error)
}

// NewRecorder returns a new idle voice Recorder.
func NewRecorder() *Recorder {
	return &Recorder{}
}

// Active reports whether microphone capture is currently running.
func (r *Recorder) Active() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.active
}

// Stop cancels any active capture session.
func (r *Recorder) Stop() {
	r.mu.Lock()
	cancel := r.cancel
	r.cancel = nil
	r.active = false
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Start begins a one-shot macOS speech recognition capture via `swift`
// (SFSpeechRecognizer + AVAudioEngine) without CGO.
func (r *Recorder) Start(onText func(text string, final bool), onError func(err error)) error {
	if runtime.GOOS != "darwin" {
		return errors.New("voice dictation requires macOS Speech Recognition")
	}
	if _, err := exec.LookPath("swift"); err != nil {
		return errors.New("swift runtime not found for macOS voice dictation")
	}
	r.Stop()

	ctx, cancel := context.WithCancel(context.Background())
	r.mu.Lock()
	r.active = true
	r.cancel = cancel
	r.onText = onText
	r.onError = onError
	r.mu.Unlock()

	go func() {
		defer func() {
			r.mu.Lock()
			r.active = false
			r.cancel = nil
			r.mu.Unlock()
		}()
		// Invoke macOS Speech framework via Swift stdin script (zero bundled binary).
		cmd := exec.CommandContext(ctx, "swift", "-")
		cmd.Stdin = strings.NewReader(swiftSpeechScript)
		out, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if msg == "" {
				msg = err.Error()
			}
			if onError != nil {
				onError(errors.New(msg))
			}
			return
		}
		text := strings.TrimSpace(string(out))
		if onText != nil && text != "" {
			onText(text, true)
		}
	}()
	return nil
}

const swiftSpeechScript = `
import Foundation
import Speech
import AVFoundation

let sema = DispatchSemaphore(value: 0)
SFSpeechRecognizer.requestAuthorization { status in
    guard status == .authorized else {
        fputs("Speech recognition permission denied.\n", stderr)
        exit(1)
    }
    sema.signal()
}
sema.wait()

let recognizer = SFSpeechRecognizer(locale: Locale(identifier: "id-ID")) ?? SFSpeechRecognizer()
guard let rec = recognizer, rec.isAvailable else {
    fputs("Speech recognizer unavailable.\n", stderr)
    exit(1)
}

let engine = AVAudioEngine()
let req = SFSpeechAudioBufferRecognitionRequest()
req.shouldReportPartialResults = false
let node = engine.inputNode
let fmt = node.outputFormat(forBus: 0)
node.installTap(onBus: 0, bufferSize: 1024, format: fmt) { buf, _ in req.append(buf) }
engine.prepare()
do { try engine.start() } catch {
    fputs("Microphone unavailable: \(error.localizedDescription)\n", stderr)
    exit(1)
}

var printed = false
let done = DispatchSemaphore(value: 0)
let task = rec.recognitionTask(with: req) { result, err in
    if let r = result, r.isFinal {
        if !printed {
            printed = true
            print(r.bestTranscription.formattedString)
        }
        done.signal()
    } else if err != nil {
        done.signal()
    }
}

DispatchQueue.global().asyncAfter(deadline: .now() + 12) {
    engine.stop()
    node.removeTap(onBus: 0)
    req.endAudio()
}
_ = done.wait(timeout: .now() + 15)
task.cancel()
`
