package studio

import (
	"encoding/json"
	"fmt"
	"strings"
)

// StudioRuntimeShimJS is the lightweight runtime injected into Studio HTML
// artifacts so they can register Live Parameters, respond to real-time updates
// without reload, expose seek/slide hooks, and preserve WebGL drawing buffers
// for reliable thumbnail & video frame capture.
const StudioRuntimeShimJS = `<script id="forge-studio-shim">
(function(){
  if (window.forgeStudio && window.forgeStudio.__installed) return;

  // Ensure WebGL contexts preserve their drawing buffer so canvas capture
  // never returns a blank black frame.
  var origGetContext = HTMLCanvasElement.prototype.getContext;
  HTMLCanvasElement.prototype.getContext = function(type, attrs) {
    if (type === 'webgl' || type === 'webgl2' || type === 'experimental-webgl') {
      attrs = Object.assign({}, attrs || {}, { preserveDrawingBuffer: true });
    }
    return origGetContext.call(this, type, attrs);
  };

  var listeners = [];
  var registeredParams = [];
  var seekFn = null;
  var slideFn = null;

  function post(type, payload) {
    try {
      if (window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.forgeStudio) {
        window.webkit.messageHandlers.forgeStudio.postMessage({ type: type, payload: payload });
      }
    } catch (_) {}
  }

  window.forgeStudio = {
    __installed: true,
    params: window.__STUDIO_PARAMS__ || {},
    registerParams: function(defs) {
      if (!Array.isArray(defs)) return;
      registeredParams = defs;
      defs.forEach(function(d) {
        if (d && d.key && !(d.key in window.forgeStudio.params)) {
          window.forgeStudio.params[d.key] = d.value;
        }
      });
      post('params_registered', defs);
    },
    getParams: function() { return registeredParams; },
    onParamChange: function(cb) {
      if (typeof cb === 'function') listeners.push(cb);
    },
    __applyParam: function(key, value) {
      window.forgeStudio.params[key] = value;
      listeners.forEach(function(cb) {
        try { cb(key, value); } catch (_) {}
      });
    },
    onSeek: function(cb) { if (typeof cb === 'function') seekFn = cb; },
    seek: function(timeSec) { if (seekFn) seekFn(timeSec); },
    onSetSlide: function(cb) { if (typeof cb === 'function') slideFn = cb; },
    setSlide: function(index) {
      if (slideFn) slideFn(index);
      else if (typeof window.showSlide === 'function') window.showSlide(index);
    }
  };
})();
</script>`

// InjectStudioShim inserts the window.forgeStudio runtime shim and initial
// params state into an HTML document right after <head> (or before </body>).
func InjectStudioShim(html []byte, params []StudioParamDef) []byte {
	src := string(html)
	if strings.Contains(src, `id="forge-studio-shim"`) {
		return html
	}
	initMap := map[string]any{}
	for _, p := range params {
		if p.Key != "" {
			initMap[p.Key] = p.Value
		}
	}
	paramsJSON, _ := json.Marshal(initMap)
	payload := fmt.Sprintf(`<script>window.__STUDIO_PARAMS__ = %s;</script>%s`, string(paramsJSON), StudioRuntimeShimJS)

	lower := strings.ToLower(src)
	if idx := strings.Index(lower, "<head>"); idx >= 0 {
		pos := idx + len("<head>")
		return []byte(src[:pos] + "\n" + payload + "\n" + src[pos:])
	}
	if idx := strings.Index(lower, "<head "); idx >= 0 {
		if end := strings.Index(lower[idx:], ">"); end >= 0 {
			pos := idx + end + 1
			return []byte(src[:pos] + "\n" + payload + "\n" + src[pos:])
		}
	}
	if idx := strings.Index(lower, "</body>"); idx >= 0 {
		return []byte(src[:idx] + "\n" + payload + "\n" + src[idx:])
	}
	return []byte(payload + "\n" + src)
}

// BuildParamChangeJS returns the JS snippet to push a live parameter update into
// the running Canvas WebView without reloading the page.
func BuildParamChangeJS(key string, value any) string {
	kb, _ := json.Marshal(key)
	vb, _ := json.Marshal(value)
	return fmt.Sprintf("if(window.forgeStudio&&window.forgeStudio.__applyParam){window.forgeStudio.__applyParam(%s,%s);}", string(kb), string(vb))
}
