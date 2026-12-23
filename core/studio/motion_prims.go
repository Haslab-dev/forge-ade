package studio

import "strings"

// ForgeMotionPrimsCSS provides the layout utility classes used by the
// deterministic motion primitives runtime.
const ForgeMotionPrimsCSS = `<style id="forge-motion-css">
.mp-m{display:inline-block;overflow:hidden;vertical-align:top;padding-bottom:.12em;margin-bottom:-.12em}
.mp-w{display:inline-block;white-space:nowrap}
.mp-c{display:inline-block}
.mp-hl{background-image:linear-gradient(color-mix(in srgb,var(--mp-tone,var(--accent,#ff4d00)) 62%,transparent),color-mix(in srgb,var(--mp-tone,var(--accent,#ff4d00)) 62%,transparent));background-repeat:no-repeat;background-position:0% 88%;background-size:0% 58%;padding:0 .1em;border-radius:.1em;-webkit-box-decoration-break:clone;box-decoration-break:clone}
.mp-ul{background-image:linear-gradient(var(--mp-tone,var(--accent,#ff4d00)),var(--mp-tone,var(--accent,#ff4d00)));background-repeat:no-repeat;background-position:0% 100%;background-size:0% .09em;padding-bottom:.1em;-webkit-box-decoration-break:clone;box-decoration-break:clone}
.mp-slot{display:inline-grid;overflow:hidden;vertical-align:top}
.mp-slot>[data-mp="word"]{grid-area:1/1;white-space:nowrap;display:inline-block}
.mp-dip{position:absolute;inset:0;z-index:999;pointer-events:none}
.mp-fx{position:absolute;inset:0;width:100%;height:100%;display:block;pointer-events:none}
</style>`

// ForgeMotionPrimsJS is a compact, self-contained deterministic seekable
// motion primitives runtime exposed as window.ForgeMotion.
// Every primitive operates purely as a deterministic function of timeline position:
// zero Math.random(), zero repeat:-1, zero wall-clock reads.
const ForgeMotionPrimsJS = `<script id="forge-motion-prims">
(function(g){
  "use strict";
  if (g.ForgeMotion && g.ForgeMotion.__installed) return;

  const EASE = { land:"power3.out", launch:"power2.in", move:"power2.inOut", overshoot:"back.out(1.5)", drift:"sine.inOut" };
  const RULES = { exitRatio:0.6, wordStaggerS:0.09, readBaseS:0.4, readPerWordS:0.32, readMinS:1.2, holdAfterLandS:1.2 };
  const fps = () => (g.__forgeFPS || 30);
  const q = (t) => Math.round(t * fps()) / fps();
  const frames = (n) => n / fps();
  const readTime = (words) => Math.max(RULES.readMinS, RULES.readBaseS + RULES.readPerWordS * Math.max(0, words));

  // Deterministic seeded PRNG (Mulberry32) replacing Math.random().
  function prng(seed){
    let a = (seed >>> 0) || 1;
    return function(){
      a = (a + 0x6D2B79F5) >>> 0;
      let t = Math.imul(a ^ (a >>> 15), 1 | a);
      t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
  }

  // Hand-formatted Indonesian currency & numbers (locale-independent determinism).
  function rp(val){
    const n = Math.round(Number(val) || 0);
    const neg = n < 0 ? "-" : "";
    const s = Math.abs(n).toString().replace(/\B(?=(\d{3})+(?!\d))/g, ".");
    return neg + "Rp" + s;
  }
  function idNumber(val, decimals){
    const d = decimals || 0;
    const x = Number(val) || 0;
    const neg = x < 0 ? "-" : "";
    const parts = Math.abs(x).toFixed(d).split(".");
    const i = parts[0].replace(/\B(?=(\d{3})+(?!\d))/g, ".");
    return neg + i + (parts[1] ? "," + parts[1] : "");
  }

  function all(t){
    if (!t) return [];
    if (typeof t === "string") return Array.from(document.querySelectorAll(t));
    if (t.nodeType === 1) return [t];
    return Array.from(t).filter(Boolean);
  }
  function plan(v, natural, o){
    v = v || {}; o = o || {};
    const exitOn = !!v.exit && !o.noExit;
    const stag = o.stagger || 0, n = Math.max(1, o.n || 1);
    const motion = v.motion != null ? v.motion : natural;
    const entNat = motion + stag * (n - 1);
    const need = entNat * (1 + (exitOn ? RULES.exitRatio : 0));
    const slot = v.duration != null ? v.duration : need + (o.hold != null ? o.hold : RULES.holdAfterLandS);
    const k = Math.min(1, slot / need);
    const at = q(v.at || 0);
    const ent = Math.max(frames(1), q(entNat * k));
    const exitDur = exitOn ? Math.max(frames(1), q(ent * RULES.exitRatio)) : 0;
    const end = q(at + Math.max(slot, ent + exitDur));
    return { at, end, k, dur: Math.max(frames(1), q(motion * k)), stag: stag * k, entrance: ent, exitDur, exitOn, exitAt: q(end - exitDur),
      result: { at, end, entrance_end: q(at + ent), exit_at: exitOn ? q(end - exitDur) : null, hold_s: q(Math.max(0, end - at - ent - exitDur)) } };
  }

  function split(el, by){
    const key = "mpSplit" + (by === "chars" ? "C" : "W");
    if (!el.dataset.mpSplit) {
      el.dataset.mpSplit = key;
      const walk = (node) => {
        Array.from(node.childNodes).forEach((c) => {
          if (c.nodeType === 1) { walk(c); return; }
          if (c.nodeType !== 3 || !c.nodeValue.trim()) return;
          const frag = document.createDocumentFragment();
          c.nodeValue.split(/(\s+)/).forEach((tok) => {
            if (!tok) return;
            if (/^\s+$/.test(tok)) { frag.appendChild(document.createTextNode(" ")); return; }
            const mask = document.createElement("span"); mask.className = "mp-m";
            const w = document.createElement("span"); w.className = "mp-w";
            if (by === "chars") Array.from(tok).forEach((ch) => { const s = document.createElement("span"); s.className = "mp-c"; s.textContent = ch; w.appendChild(s); });
            else w.textContent = tok;
            mask.appendChild(w); frag.appendChild(mask);
          });
          node.replaceChild(frag, c);
        });
      };
      walk(el);
    }
    return Array.from(el.querySelectorAll(by === "chars" ? ".mp-c" : ".mp-w"));
  }

  const FM = {
    __installed: true, EASE, RULES, fps, q, frames, readTime, prng, rp, idNumber, plan, split,
    fade(tl, target, v){
      const els = all(target), p = plan(v, 0.45);
      tl.fromTo(els, { opacity: 0 }, { opacity: 1, duration: p.dur, ease: EASE.land }, p.at);
      if (p.exitOn) tl.to(els, { opacity: 0, duration: p.exitDur, ease: EASE.launch }, p.exitAt);
      return p.result;
    },
    rise(tl, target, v){
      v = v || {}; const els = all(target), y = v.y != null ? v.y : 42;
      const p = plan(v, 0.55, { n: els.length, stagger: v.stagger != null ? v.stagger : 0.08 });
      tl.fromTo(els, { opacity: 0, y }, { opacity: 1, y: 0, duration: p.dur, ease: EASE.land, stagger: p.stag }, p.at);
      if (p.exitOn) tl.to(els, { opacity: 0, y: -y * 0.6, duration: p.exitDur, ease: EASE.launch }, p.exitAt);
      return p.result;
    },
    pop(tl, target, v){
      v = v || {}; const els = all(target), s0 = v.fromScale != null ? v.fromScale : 0.85;
      const p = plan(v, 0.38, { n: els.length, stagger: v.stagger || 0.06 });
      tl.fromTo(els, { opacity: 0, scale: s0 }, { opacity: 1, scale: 1, duration: p.dur, ease: v.overshoot ? EASE.overshoot : EASE.land, stagger: p.stag }, p.at);
      if (p.exitOn) tl.to(els, { opacity: 0, scale: 0.9, duration: p.exitDur, ease: EASE.launch }, p.exitAt);
      return p.result;
    },
    blurIn(tl, target, v){
      v = v || {}; const els = all(target), p = plan(v, 0.65);
      tl.fromTo(els, { opacity: 0, filter: "blur(18px)", y: v.y || 14 }, { opacity: 1, filter: "blur(0px)", y: 0, duration: p.dur, ease: EASE.land }, p.at);
      if (p.exitOn) tl.to(els, { opacity: 0, filter: "blur(12px)", duration: p.exitDur, ease: EASE.launch }, p.exitAt);
      return p.result;
    },
    clipReveal(tl, target, v){
      v = v || {}; const els = all(target), p = plan(v, 0.75);
      const fromClip = v.direction === "up" ? "inset(100% 0% 0% 0%)" : "inset(0% 100% 0% 0%)";
      tl.fromTo(els, { clipPath: fromClip }, { clipPath: "inset(0% 0% 0% 0%)", duration: p.dur, ease: EASE.land }, p.at);
      return p.result;
    },
    perWordRise(tl, target, v){
      v = v || {}; const root = all(target)[0]; if (!root) return null;
      const words = split(root, "words");
      const p = plan(v, 0.5, { n: words.length, stagger: v.stagger != null ? v.stagger : RULES.wordStaggerS });
      tl.fromTo(words, { yPercent: 115, opacity: 0 }, { yPercent: 0, opacity: 1, duration: p.dur, ease: EASE.land, stagger: p.stag }, p.at);
      return p.result;
    },
    countUp(tl, target, v){
      v = v || {}; const el = all(target)[0]; if (!el) return null;
      const from = Number(v.from || 0), to = Number(v.to || 100), dec = v.decimals || 0;
      const p = plan(v, 1.3); const state = { val: from };
      tl.to(state, { val: to, duration: p.dur, ease: EASE.land, onUpdate: () => {
        el.textContent = v.rupiah ? rp(state.val) : idNumber(state.val, dec) + (v.suffix || "");
      } }, p.at);
      return p.result;
    },
    highlightSweep(tl, target, v){
      const els = all(target), p = plan(v, 0.6);
      els.forEach((el) => el.classList.add("mp-hl"));
      tl.fromTo(els, { backgroundSize: "0% 58%" }, { backgroundSize: "100% 58%", duration: p.dur, ease: EASE.move }, p.at);
      return p.result;
    },
    underlineDraw(tl, target, v){
      const els = all(target), p = plan(v, 0.55);
      els.forEach((el) => el.classList.add("mp-ul"));
      tl.fromTo(els, { backgroundSize: "0% 0.09em" }, { backgroundSize: "100% 0.09em", duration: p.dur, ease: EASE.land }, p.at);
      return p.result;
    },
    kenBurns(tl, target, v){
      v = v || {}; const els = all(target), p = plan(v, 4.0, { noExit: true });
      tl.fromTo(els, { scale: v.from || 1.0 }, { scale: v.to || 1.08, duration: p.dur, ease: EASE.drift }, p.at);
      return p.result;
    },
    confettiBurst(tl, canvasTarget, v){
      v = v || {}; const cv = all(canvasTarget)[0]; if (!cv || !cv.getContext) return null;
      const ctx = cv.getContext("2d"), rng = prng(v.seed || 42), count = Math.min(v.count || 120, 600);
      const colors = v.colors || ["#ff4d00","#38bdf8","#22c55e","#f59e0b","#eceef2"];
      const ox = (v.origin && v.origin[0] != null ? v.origin[0] : 50) / 100;
      const oy = (v.origin && v.origin[1] != null ? v.origin[1] : 50) / 100;
      const parts = Array.from({ length: count }, () => ({
        ang: (rng() - 0.5) * Math.PI * 1.4 - Math.PI / 2,
        spd: 240 + rng() * 540, sz: 6 + rng() * 8, rot: rng() * 6.28, spin: (rng() - 0.5) * 10,
        col: colors[Math.floor(rng() * colors.length)],
      }));
      const p = plan(v, v.life || 2.2, { noExit: true }), st = { t: 0 };
      const draw = (lt) => {
        const W = cv.width = cv.clientWidth || 1280, H = cv.height = cv.clientHeight || 720;
        ctx.clearRect(0, 0, W, H);
        const alpha = Math.max(0, 1 - lt / p.dur);
        ctx.globalAlpha = alpha;
        parts.forEach((pt) => {
          const x = ox * W + Math.cos(pt.ang) * pt.spd * lt;
          const y = oy * H + Math.sin(pt.ang) * pt.spd * lt + 0.5 * 580 * lt * lt;
          ctx.save(); ctx.translate(x, y); ctx.rotate(pt.rot + pt.spin * lt);
          ctx.fillStyle = pt.col; ctx.fillRect(-pt.sz/2, -pt.sz/4, pt.sz, pt.sz/2); ctx.restore();
        });
        ctx.globalAlpha = 1;
      };
      tl.to(st, { t: p.dur, duration: p.dur, ease: "none", onUpdate: () => draw(st.t) }, p.at);
      return p.result;
    }
  };
  g.ForgeMotion = FM;
})(window);
</script>`

// InjectMotionRuntime inserts the window.ForgeMotion CSS & JS
// runtime into an HTML motion document alongside window.forgeStudio.
func InjectMotionRuntime(html []byte, params []StudioParamDef) []byte {
	withShim := InjectStudioShim(html, params)
	src := string(withShim)
	if strings.Contains(src, `id="forge-motion-prims"`) {
		return withShim
	}
	payload := ForgeMotionPrimsCSS + "\n" + ForgeMotionPrimsJS
	lower := strings.ToLower(src)
	if idx := strings.Index(lower, "</head>"); idx >= 0 {
		return []byte(src[:idx] + "\n" + payload + "\n" + src[idx:])
	}
	if idx := strings.Index(lower, "</body>"); idx >= 0 {
		return []byte(src[:idx] + "\n" + payload + "\n" + src[idx:])
	}
	return []byte(payload + "\n" + src)
}
