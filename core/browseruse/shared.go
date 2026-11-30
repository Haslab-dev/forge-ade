package browseruse

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Shared definitions for both engines: the snapshot/ref contract, key names,
// and the page-side scripts that drive snapshot → act → verify.

type refRect struct {
	Found bool    `json:"found"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
}

// cdpKeyMap translates friendly key names to CDP key descriptors.
var cdpKeyMap = map[string]struct {
	code      string
	key       string
	keyCode   int
	windowsVK int
}{
	"enter":      {"Enter", "Enter", 13, 13},
	"tab":        {"Tab", "Tab", 9, 9},
	"escape":     {"Escape", "Escape", 27, 27},
	"backspace":  {"Backspace", "Backspace", 8, 8},
	"delete":     {"Delete", "Delete", 46, 46},
	"space":      {"Space", " ", 32, 32},
	"arrowup":    {"ArrowUp", "ArrowUp", 38, 38},
	"arrowdown":  {"ArrowDown", "ArrowDown", 40, 40},
	"arrowleft":  {"ArrowLeft", "ArrowLeft", 37, 37},
	"arrowright": {"ArrowRight", "ArrowRight", 39, 39},
	"home":       {"Home", "Home", 36, 36},
	"end":        {"End", "End", 35, 35},
	"pageup":     {"PageUp", "PageUp", 33, 33},
	"pagedown":   {"PageDown", "PageDown", 34, 34},
}

// findRefHelperJS locates an element by data-fref (stripping optional '@'
// prefix), css:<selector>, or text:<substring>, traversing open shadow roots
// and same-origin iframes.
const findRefHelperJS = `const __forgeFind = (target) => {
  if (!target) return null;
  const raw = String(target).trim();
  const isCSS = raw.startsWith('css:');
  const isText = raw.startsWith('text:');
  const cleanRef = raw.startsWith('@') ? raw.slice(1) : raw;
  const needle = isText ? raw.slice(5).trim().toLowerCase() : '';
  const cssSel = isCSS ? raw.slice(4).trim() : '';
  const searchRoot = (root) => {
    if (!root) return null;
    if (isCSS) {
      try {
        const hit = root.querySelector(cssSel);
        if (hit) return hit;
      } catch (e) {}
    } else if (isText) {
      const skip = {SCRIPT:1, STYLE:1, NOSCRIPT:1, TEMPLATE:1, HEAD:1, META:1, LINK:1, TITLE:1};
      const all = root.querySelectorAll ? root.querySelectorAll('*') : [];
      for (const el of all) {
        if (skip[el.tagName]) continue;
        if (el.children.length === 0) {
          const txt = ((el.innerText || el.textContent || el.value || '') + '').replace(/\s+/g, ' ').trim().toLowerCase();
          if (txt && txt.includes(needle)) return el;
        }
      }
      for (const el of all) {
        if (skip[el.tagName]) continue;
        const txt = ((el.innerText || el.value || '') + '').replace(/\s+/g, ' ').trim().toLowerCase();
        if (txt && txt.includes(needle)) return el;
      }
    } else {
      const hit = root.querySelector('[data-fref="' + cleanRef + '"]');
      if (hit) return hit;
    }
    const hosts = root.querySelectorAll ? root.querySelectorAll('*') : [];
    for (const h of hosts) {
      if (h.shadowRoot) {
        const sub = searchRoot(h.shadowRoot);
        if (sub) return sub;
      }
      if (h.tagName === 'IFRAME') {
        try {
          if (h.contentDocument) {
            const sub = searchRoot(h.contentDocument);
            if (sub) return sub;
          }
        } catch (e) {}
      }
    }
    return null;
  };
  return searchRoot(document);
};`

// resolveRefScript (fmt.Sprintf %q for the ref) scrolls a snapshot ref into
// view and returns its viewport rect.
const resolveRefScript = `((ref) => {
  ` + findRefHelperJS + `
  const el = __forgeFind(ref);
  if (!el) return JSON.stringify({found: false});
  el.scrollIntoView({block: 'center', inline: 'center'});
  const r = el.getBoundingClientRect();
  return JSON.stringify({found: true, x: r.x + r.width / 2, y: r.y + r.height / 2, w: r.width, h: r.height});
})(%q)`

// pageStatusScript returns url + title as JSON (status polling for the
// in-app engine, which has no navigation delegate).
const pageStatusScript = `JSON.stringify({url: location.href, title: document.title, ready: document.readyState})`

// insertTextScript inserts a printable character into the focused element.
const insertTextScript = `((ch) => { document.execCommand('insertText', false, ch); return 'ok'; })(%q)`

// normalizeURL applies scheme defaults: http for local hosts, https otherwise.
func normalizeURL(raw string) string {
	if strings.Contains(raw, "://") ||
		strings.HasPrefix(raw, "about:") ||
		strings.HasPrefix(raw, "data:") ||
		strings.HasPrefix(raw, "file:") {
		return raw
	}
	if strings.HasPrefix(raw, "localhost") ||
		strings.HasPrefix(raw, "127.0.0.1") ||
		strings.HasPrefix(raw, "[::1]") ||
		strings.HasPrefix(raw, "0.0.0.0") {
		return "http://" + raw
	}
	// Bare host:port (e.g. "myhost:3000") → http.
	if i := strings.Index(raw, ":"); i > 0 && !strings.Contains(raw[:i], "/") {
		if _, err := strconv.Atoi(strings.TrimSuffix(raw[i+1:], "/")); err == nil {
			return "http://" + raw
		}
	}
	return "https://" + raw
}

// pageLoadCountExpr reads the per-document load counter as a STRING (never a
// bare scalar — WKWebView's JSON serialization throws on scalar NSNumber
// results). Both engines inject the counter script at document start
// (WKUserScript on the in-app engine, Page.addScriptToEvaluateOnNewDocument
// on cdp); it survives reloads via sessionStorage, so "the page reloaded" is
// observable from JS.
const pageLoadCountExpr = `String(Number(window.__forgeLoads || 1))`

// reloadTraceExpr reads the JS-initiated reload trace (stack of each
// location.reload call, captured by loadCounterScript).
const reloadTraceExpr = `String(sessionStorage.getItem('__forgeReloadTrace') || '')`

// parseLoadCount extracts the count from the JSON-encoded result of
// pageLoadCountExpr (e.g. the raw JSON string "7"), tolerating engines that
// hand back a number or garbage.
func parseLoadCount(raw json.RawMessage) int {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n > 0 {
			return n
		}
	}
	var n int
	if json.Unmarshal(raw, &n) == nil && n > 0 {
		return n
	}
	return 1
}

// loadCounterScript is the document-start counter + frontend diagnostics
// injection. The in-app engine's ObjC copy (iab_create_impl) uses it at
// document start, and ensureDiagnosticsScript installs it idempotently on pages
// whose engine evaluates JS after navigation. It captures:
//   - per-tab load count (__forgeLoads) + reload stack trace (__forgeReloadTrace)
//   - console.error / console.warn, uncaught window errors, unhandled rejections
//   - failed fetch() and XMLHttpRequest responses (status >= 400 or network error)
const loadCounterScript = `try{
if(!window.__forgeBootstrapped){
  window.__forgeBootstrapped=true;
  var n=parseInt(sessionStorage.getItem('__forgeLoads')||'0')+1;
  sessionStorage.setItem('__forgeLoads',String(n));
  window.__forgeLoads=n;
  if(!window.__forgeReloadHooked){
    window.__forgeReloadHooked=true;
    var origReload=location.reload.bind(location);
    location.reload=function(){
      try{
        var t=JSON.parse(sessionStorage.getItem('__forgeReloadTrace')||'[]');
        t.push({t:Date.now(),href:String(location.href),stack:String(new Error().stack||'').split('\n').slice(1,6).join(' | ')});
        sessionStorage.setItem('__forgeReloadTrace',JSON.stringify(t.slice(-8)));
      }catch(e){}
      return origReload();
    };
  }
  if(!window.__forgeDiagnostics){
    var diag={consoleErrors:[],consoleWarnings:[],pageErrors:[],networkErrors:[]};
    var push=function(arr,item){
      arr.push(item);
      if(arr.length>100)arr.shift();
    };
    var fmtArgs=function(args){
      try{
        return Array.prototype.slice.call(args).map(function(a){
          if(typeof a==='string')return a;
          if(a instanceof Error)return a.stack||a.message||String(a);
          try{return JSON.stringify(a);}catch(_){return String(a);}
        }).join(' ').slice(0,500);
      }catch(e){return '';}
    };
    var origErr=console.error?console.error.bind(console):null;
    if(origErr){
      console.error=function(){
        push(diag.consoleErrors,{t:Date.now(),msg:fmtArgs(arguments)});
        return origErr.apply(console,arguments);
      };
    }
    var origWarn=console.warn?console.warn.bind(console):null;
    if(origWarn){
      console.warn=function(){
        push(diag.consoleWarnings,{t:Date.now(),msg:fmtArgs(arguments)});
        return origWarn.apply(console,arguments);
      };
    }
    window.addEventListener('error',function(ev){
      push(diag.pageErrors,{t:Date.now(),msg:String(ev.message||'error'),src:String(ev.filename||''),line:ev.lineno||0});
    });
    window.addEventListener('unhandledrejection',function(ev){
      var r=ev.reason;
      push(diag.pageErrors,{t:Date.now(),msg:'UnhandledRejection: '+(r&&r.message?r.message:String(r)).slice(0,400)});
    });
    if(typeof window.fetch==='function'){
      var origFetch=window.fetch.bind(window);
      window.fetch=function(input,init){
        var reqUrl=(typeof input==='string')?input:(input&&input.url?input.url:String(input));
        var method=(init&&init.method)||(input&&input.method)||'GET';
        return origFetch(input,init).then(function(resp){
          if(!resp.ok){
            push(diag.networkErrors,{t:Date.now(),kind:'fetch',method:method,url:String(reqUrl).slice(0,300),status:resp.status});
          }
          return resp;
        },function(err){
          push(diag.networkErrors,{t:Date.now(),kind:'fetch',method:method,url:String(reqUrl).slice(0,300),error:String(err&&err.message?err.message:err).slice(0,200)});
          throw err;
        });
      };
    }
    if(typeof XMLHttpRequest==='function'){
      var origOpen=XMLHttpRequest.prototype.open;
      var origSend=XMLHttpRequest.prototype.send;
      XMLHttpRequest.prototype.open=function(m,u){
        this.__forgeMethod=m||'GET';
        this.__forgeUrl=String(u||'').slice(0,300);
        return origOpen.apply(this,arguments);
      };
      XMLHttpRequest.prototype.send=function(){
        var xhr=this;
        xhr.addEventListener('loadend',function(){
          if(xhr.status===0||xhr.status>=400){
            push(diag.networkErrors,{t:Date.now(),kind:'xhr',method:xhr.__forgeMethod||'GET',url:xhr.__forgeUrl||'',status:xhr.status});
          }
        });
        return origSend.apply(this,arguments);
      };
    }
    window.__forgeDiagnostics=diag;
  }
}
}catch(e){window.__forgeLoads=window.__forgeLoads||1;}`

// clickScript (fmt.Sprintf %q for the ref) synthesizes a full pointer + click
// event sequence on the element — works for React/Vue/etc. handlers. Returns
// the element's label afterwards so the model immediately sees the effect.
const clickScript = `((ref) => {
  ` + findRefHelperJS + `
  const el = __forgeFind(ref);
  if (!el) return JSON.stringify({found: false});
  el.scrollIntoView({block: 'center', inline: 'center'});
  const r = el.getBoundingClientRect();
  const opts = {bubbles: true, cancelable: true, composed: true, view: window,
                clientX: r.x + r.width / 2, clientY: r.y + r.height / 2, button: 0};
  try { el.dispatchEvent(new PointerEvent('pointerdown', Object.assign({pointerId: 1, isPrimary: true, pointerType: 'mouse'}, opts))); } catch (e) {}
  el.dispatchEvent(new MouseEvent('mousedown', opts));
  try { el.dispatchEvent(new PointerEvent('pointerup', Object.assign({pointerId: 1, isPrimary: true, pointerType: 'mouse'}, opts))); } catch (e) {}
  el.dispatchEvent(new MouseEvent('mouseup', opts));
  el.click();
  const label = ((el.innerText || el.value || '') + '').replace(/\s+/g, ' ').trim().slice(0, 60);
  return JSON.stringify({found: true, clicked_label: label, href: location.href, loads: window.__forgeLoads || 1});
})(%q)`

// typeScript (refs + %q for text) focuses the element and sets its value with
// framework-compatible input/change events.
const typeScript = `((ref, text) => {
  ` + findRefHelperJS + `
  const el = __forgeFind(ref);
  if (!el) return JSON.stringify({found: false});
  el.focus();
  if (el.isContentEditable) {
    el.textContent = text;
    el.dispatchEvent(new InputEvent('input', {bubbles: true, data: text}));
    return JSON.stringify({found: true});
  }
  const win = el.ownerDocument && el.ownerDocument.defaultView ? el.ownerDocument.defaultView : window;
  const proto = el.tagName === 'TEXTAREA' ? win.HTMLTextAreaElement.prototype : win.HTMLInputElement.prototype;
  const desc = Object.getOwnPropertyDescriptor(proto, 'value');
  if (desc && desc.set) {
    desc.set.call(el, text);
  } else {
    el.value = text;
  }
  el.dispatchEvent(new Event('input', {bubbles: true}));
  el.dispatchEvent(new Event('change', {bubbles: true}));
  return JSON.stringify({found: true});
})(%q, %q)`

// submitScript presses Enter on the active element and submits the owning
// form when one exists.
const submitScript = `(() => {
  const el = document.activeElement;
  if (el) {
    const opts = {bubbles: true, cancelable: true, key: 'Enter', code: 'Enter', keyCode: 13, which: 13};
    el.dispatchEvent(new KeyboardEvent('keydown', opts));
    el.dispatchEvent(new KeyboardEvent('keypress', opts));
    el.dispatchEvent(new KeyboardEvent('keyup', opts));
    if (el.form && typeof el.form.requestSubmit === 'function') { el.form.requestSubmit(); }
    else if (el.form) { el.form.submit(); }
  }
  return 'ok';
})()`

// keyScript (fmt.Sprintf %q for name/key/code) dispatches a keyboard event on
// the active element.
const keyScript = `((name, code, keyCode) => {
  const target = document.activeElement || document.body;
  const base = {bubbles: true, cancelable: true, key: name, code: code};
  const down = Object.assign({}, base, {keyCode: keyCode, which: keyCode});
  target.dispatchEvent(new KeyboardEvent('keydown', down));
  target.dispatchEvent(new KeyboardEvent('keypress', down));
  target.dispatchEvent(new KeyboardEvent('keyup', down));
  return 'ok';
})(%q, %q, %d)`

// snapshotScript walks the DOM and emits a compact YAML-ish outline of
// headings, text, and interactive elements. Interactive elements get a
// data-fref attribute that Click/Type resolve later — the same ref pattern
// Playwright's aria snapshot uses.
const snapshotScript = `(() => {
  const INTERACTIVE = 'a[href],button,input,textarea,select,summary,[contenteditable=""],[contenteditable="true"],[role="button"],[role="link"],[role="checkbox"],[role="radio"],[role="tab"],[role="menuitem"],[role="option"],[role="switch"],[role="textbox"],[role="combobox"],[onclick]';
  let n = 0, out = [];
  const clean = (s, max) => (s || '').replace(/\s+/g, ' ').trim().slice(0, max || 90);
  const roleOf = (el) => {
    const r = el.getAttribute('role');
    if (r) return r;
    const tag = el.tagName.toLowerCase();
    if (tag === 'a') return 'link';
    if (tag === 'button') return 'button';
    if (tag === 'input') {
      const t = (el.type || 'text').toLowerCase();
      if (t === 'checkbox') return 'checkbox';
      if (t === 'radio') return 'radio';
      if (['submit','button','reset'].includes(t)) return 'button';
      return 'textbox';
    }
    if (tag === 'textarea') return 'textbox';
    if (tag === 'select') return 'combobox';
    if (tag === 'summary') return 'summary';
    return tag;
  };
  const visible = (el) => {
    const r = el.getBoundingClientRect();
    if (r.width < 2 && r.height < 2) return false;
    const st = getComputedStyle(el);
    return st.visibility !== 'hidden' && st.display !== 'none';
  };
  const walk = (node, depth) => {
    if (!node || out.length > 450) return;
    const children = node.children || [];
    for (const el of children) {
      const tag = el.tagName.toLowerCase();
      if (['script','style','noscript','svg','path','template'].includes(tag)) continue;
      if (tag === 'iframe') {
        try {
          if (el.contentDocument && el.contentDocument.body && visible(el)) {
            out.push('--- iframe ---');
            walk(el.contentDocument.body, depth + 1);
          }
        } catch (e) {}
        continue;
      }
      if (!visible(el)) continue;
      const isInteractive = el.matches(INTERACTIVE);
      const isHeading = /^h[1-6]$/.test(tag);
      const isImg = tag === 'img' && el.getAttribute('alt');
      const ownText = Array.from(el.childNodes).filter(c => c.nodeType === 3).map(c => c.textContent).join(' ');
      if (isInteractive) {
        const ref = 'e' + (++n);
        el.setAttribute('data-fref', ref);
        const role = roleOf(el);
        let label = clean(el.getAttribute('aria-label') || el.getAttribute('placeholder') || el.innerText || el.value || ownText || el.getAttribute('title') || el.getAttribute('name'));
        if (role === 'textbox' || role === 'combobox') {
          const val = clean(el.value || '', 60);
          out.push('- ref=' + ref + ': ' + role + (label ? ' "' + label + '"' : '') + (val ? ' value="' + val + '"' : ' [empty]'));
        } else if (role === 'checkbox' || role === 'radio' || role === 'switch') {
          out.push('- ref=' + ref + ': ' + role + (label ? ' "' + label + '"' : '') + (el.checked ? ' [checked]' : ' [unchecked]'));
        } else if (role === 'link' && el.getAttribute('href')) {
          out.push('- ref=' + ref + ': link "' + (label || '[no text]') + '" -> ' + clean(el.getAttribute('href'), 120));
        } else {
          out.push('- ref=' + ref + ': ' + role + (label ? ' "' + label + '"' : ' [no text]'));
        }
      } else if (isHeading) {
        out.push('#' + tag[1] + ' ' + clean(el.innerText));
      } else if (isImg) {
        out.push('- image "' + clean(el.getAttribute('alt'), 60) + '"');
      } else if (tag === 'p' || tag === 'li' || tag === 'blockquote') {
        const t = clean(el.innerText, 200);
        if (t) out.push((tag === 'li' ? '- ' : '') + t);
      } else if (ownText && ownText.trim().length > 2 && el.children.length === 0) {
        out.push(clean(ownText, 160));
      }
      if (el.shadowRoot && depth < 40) walk(el.shadowRoot, depth + 1);
      if (tag !== 'select' && depth < 40) walk(el, depth + 1);
    }
  };
  if (document.body) walk(document.body, 0);
  const title = document.title || location.href;
  return 'page: ' + title + ' (load ' + (window.__forgeLoads || 1) + ')\n' + (out.length ? out.join('\n') : '(no interactive elements found)');
})()`

// pickElementScript arms the element picker (element-select-for-chat in the
// viewer). Returns "armed" immediately; the user's next click stores the
// picked element as JSON in window.__forgePickResult (engines poll for it).
const pickElementScript = `(() => {
  if (window.__forgePicker) return 'already-armed';
  window.__forgePickResult = undefined;
  let lastOutlined = null;
  const outline = (el, on) => {
    if (lastOutlined) { lastOutlined.style.outline = ''; lastOutlined.style.outlineOffset = ''; }
    lastOutlined = null;
    if (on && el) { el.style.outline = '2px solid #6ea8fe'; el.style.outlineOffset = '-2px'; lastOutlined = el; }
  };
  const move = (ev) => outline(ev.target, true);
  const cleanup = () => {
    document.removeEventListener('mousemove', move, true);
    document.removeEventListener('click', click, true);
    outline(null, false);
    delete window.__forgePicker;
  };
  const click = (ev) => {
    ev.preventDefault(); ev.stopPropagation();
    const el = ev.target;
    const path = [];
    let n = el;
    while (n && n.nodeType === 1 && path.length < 6) {
      let sel = n.tagName.toLowerCase();
      if (n.id) sel += '#' + n.id;
      else if (n.getAttribute('data-testid')) sel += '[data-testid="' + n.getAttribute('data-testid') + '"]';
      else if (n.getAttribute('name')) sel += '[name="' + n.getAttribute('name') + '"]';
      path.push(sel);
      n = n.parentElement;
    }
    window.__forgePickResult = JSON.stringify({
      selector: path.join(' > '),
      tag: el.tagName.toLowerCase(),
      text: (el.innerText || el.value || '').replace(/\s+/g, ' ').trim().slice(0, 120),
      role: el.getAttribute('role') || '',
      rect: ((r) => ({x: r.x, y: r.y, w: r.width, h: r.height}))(el.getBoundingClientRect())
    });
    cleanup();
  };
  document.addEventListener('mousemove', move, true);
  document.addEventListener('click', click, true);
  window.__forgePicker = cleanup;
  setTimeout(() => {
    if (window.__forgePicker === cleanup && window.__forgePickResult === undefined) {
      window.__forgePickResult = JSON.stringify({cancelled: true});
      cleanup();
    }
  }, 30000);
  return 'armed';
})()`

// buildEvalScript wraps user JS (expression or statement body) into a synchronous
// IIFE returning a JSON string `{ok:true, value:...}` or `{ok:false, error:...}`
// so WKWebView.evaluateJavaScript (which rejects Promises) works everywhere.
func buildEvalScript(userCode string) string {
	trimmed := strings.TrimSpace(userCode)
	return fmt.Sprintf(`(() => {
  try {
    let __fn;
    const __src = %q;
    try {
      __fn = new Function('return (' + __src + ')');
    } catch (_) {
      __fn = new Function(__src);
    }
    const __res = __fn();
    if (__res && typeof __res.then === 'function') {
      return JSON.stringify({ok: false, error: 'async Promises are not supported by synchronous page eval'});
    }
    return JSON.stringify({ok: true, value: __res === undefined ? null : __res});
  } catch (e) {
    return JSON.stringify({ok: false, error: (e && (e.stack || e.message)) ? String(e.stack || e.message) : String(e)});
  }
})()`, trimmed)
}

// waitForTargetScript (fmt.Sprintf %q for target) checks if a ref, css:selector,
// or text:substring is present and visible on the page. Bare targets without a
// prefix are matched as CSS selector first, then case-insensitive page text.
const waitForTargetScript = `((target) => {
  ` + findRefHelperJS + `
  const raw = String(target || '').trim();
  if (!raw) return JSON.stringify({found: false});
  let el = null;
  if (raw.startsWith('css:') || raw.startsWith('text:') || raw.startsWith('@') || /^e\d+$/.test(raw)) {
    el = __forgeFind(raw);
  } else {
    el = __forgeFind('css:' + raw);
    if (!el) el = __forgeFind('text:' + raw);
  }
  if (!el) return JSON.stringify({found: false});
  const r = el.getBoundingClientRect();
  const st = getComputedStyle(el);
  const vis = (r.width >= 1 || r.height >= 1) && st.visibility !== 'hidden' && st.display !== 'none';
  if (!vis) return JSON.stringify({found: false, visible: false});
  const txt = ((el.innerText || el.value || '') + '').replace(/\s+/g, ' ').trim().slice(0, 120);
  return JSON.stringify({found: true, visible: true, tag: el.tagName.toLowerCase(), text: txt});
})(%q)`

// diagnosticsScript (fmt.Sprintf %t for clear) reads frontend console errors,
// warnings, uncaught page errors, and failed fetch/XHR requests.
const diagnosticsScript = `((clear) => {
  const d = window.__forgeDiagnostics || {consoleErrors:[],consoleWarnings:[],pageErrors:[],networkErrors:[]};
  const out = {
    url: location.href,
    title: document.title,
    readyState: document.readyState,
    loads: window.__forgeLoads || 1,
    consoleErrors: d.consoleErrors.slice(),
    consoleWarnings: d.consoleWarnings.slice(),
    pageErrors: d.pageErrors.slice(),
    networkErrors: d.networkErrors.slice()
  };
  if (clear && window.__forgeDiagnostics) {
    d.consoleErrors.length = 0;
    d.consoleWarnings.length = 0;
    d.pageErrors.length = 0;
    d.networkErrors.length = 0;
  }
  return JSON.stringify(out);
})(%t)`

// scrollPageScript scrolls in any direction (up/down/left/right/top/bottom).
const scrollPageScript = `((dir, amount) => {
  const px = (amount > 0 ? amount : 5) * 100;
  switch (String(dir || 'down').toLowerCase()) {
    case 'up': window.scrollBy(0, -px); break;
    case 'left': window.scrollBy(-px, 0); break;
    case 'right': window.scrollBy(px, 0); break;
    case 'top': window.scrollTo(0, 0); break;
    case 'bottom': window.scrollTo(0, document.documentElement.scrollHeight || document.body.scrollHeight || 0); break;
    default: window.scrollBy(0, px); break;
  }
  return JSON.stringify({scrollX: window.scrollX, scrollY: window.scrollY});
})(%q, %d)`
