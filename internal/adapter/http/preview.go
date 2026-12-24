package http

import nethttp "net/http"

// previewPolicy gives the previewed document an opaque origin. Its sandbox
// persists even when untrusted content navigates the frame to a different
// document.
const previewPolicy = "sandbox allow-scripts; default-src http: https: data: blob:; script-src http: https: blob: 'unsafe-inline' 'unsafe-eval'; worker-src blob:; style-src http: https: 'unsafe-inline'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'"

// htmlPreview serves the shell that an HTML preview runs in. The shell holds
// no user data: the page that frames it posts the source.
func htmlPreview(w nethttp.ResponseWriter, _ *nethttp.Request) {
	w.Header().Set("Content-Security-Policy", previewPolicy)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(previewShell))
}

// previewShell replaces itself with the posted source and, when asked to,
// keeps the framing page told of the content's height.
const previewShell = `<!doctype html><html><head><meta charset="utf-8"></head><body><script>
addEventListener('message', function receive(event) {
  if (event.source !== parent || !event.data || typeof event.data.source !== 'string') return;
  removeEventListener('message', receive);
  parent.postMessage('nucleus-html-preview-ready', '*');
  document.open(); document.write(event.data.source); document.close();
  if (!event.data.automatic) return;
  // Root scrollHeight has a viewport-sized floor. Measure visible content instead.
  var timer, lastHeight = 0, observedRoot;
  function elementSizing(element) {
    var explicit = false, viewportRelative = false, top = '', bottom = '';
    function check(style) {
      ['height', 'min-height'].forEach(function(name) {
        var value = style.getPropertyValue(name);
        if (value && value !== 'auto' && value !== '0' && value !== '0px') explicit = true;
        if (/(?:[svld]?vh|%)/i.test(value)) viewportRelative = true;
      });
      ['top', 'bottom'].forEach(function(name) {
        var value = style.getPropertyValue(name);
        if (/(?:[svld]?vh|%)/i.test(value)) viewportRelative = true;
        if (value && name === 'top') top = value;
        if (value && name === 'bottom') bottom = value;
      });
    }
    function rules(list) {
      for (var i = 0; i < list.length; i++) {
        var rule = list[i];
        if (rule.selectorText) {
          try { if (element.matches(rule.selectorText)) check(rule.style); } catch (_) {}
        } else if (rule.cssRules && (!rule.conditionText || !rule.media || matchMedia(rule.conditionText).matches)) {
          rules(rule.cssRules);
        }
      }
    }
    for (var i = 0; i < document.styleSheets.length; i++) {
      try { rules(document.styleSheets[i].cssRules); } catch (_) {} // Cross-origin sheets may not expose rules.
    }
    check(element.style);
    if (element.computedStyleMap) {
      var map = element.computedStyleMap(), height = map.get('height').toString(), min = map.get('min-height').toString();
      explicit = (height !== 'auto' || (min !== 'auto' && min !== '0px'));
      top = map.get('top').toString(); bottom = map.get('bottom').toString();
    }
    return { explicit: explicit, viewportRelative: viewportRelative, bottomAnchored: (!top || top === 'auto') && !!bottom && bottom !== 'auto' };
  }
  function measure() {
    timer = null;
    var body = document.body, bottom = 1, fixedBottom = 0;
    if (!body) return;
    var scrollY = window.scrollY;
    function visibleBottom(element, rect, margin) {
      var top = rect.top, end = rect.bottom + margin;
      for (var ancestor = element.parentElement; ancestor; ancestor = ancestor.parentElement) {
        var overflow = getComputedStyle(ancestor).overflowY;
        if (overflow === 'hidden' || overflow === 'clip' || overflow === 'scroll' || overflow === 'auto') {
          var clip = ancestor.getBoundingClientRect();
          top = Math.max(top, clip.top + ancestor.clientTop);
          end = Math.min(end, clip.top + ancestor.clientTop + ancestor.clientHeight);
        }
      }
      return end > top ? end + scrollY : 0;
    }
    // A range over the entire body includes invisible overflow; only measure its direct text.
    for (var node = body.firstChild; node; node = node.nextSibling) {
      if (node.nodeType !== 3 || !node.textContent.trim()) continue;
      var range = document.createRange(); range.selectNode(node);
      var rects = range.getClientRects();
      for (var r = 0; r < rects.length; r++) bottom = Math.max(bottom, rects[r].bottom + scrollY);
    }
    var elements = body.querySelectorAll('*');
    for (var i = 0; i < elements.length; i++) {
      var element = elements[i], rect = element.getBoundingClientRect(), style = getComputedStyle(element);
      if (style.display === 'none' || style.visibility === 'hidden') continue;
      var end = visibleBottom(element, rect, parseFloat(style.marginBottom) || 0);
      if (style.position === 'fixed') {
        var fixedSizing = elementSizing(element);
        if (fixedSizing.viewportRelative || fixedSizing.bottomAnchored) end = Math.min(end, innerHeight + scrollY);
        fixedBottom = Math.max(fixedBottom, end);
        continue;
      }
      bottom = Math.max(bottom, end);
    }
    var bodyStyle = getComputedStyle(body), bodyRect = body.getBoundingClientRect();
    function pseudoHeight(name) {
      var style = getComputedStyle(body, name);
      if (style.content === 'none' || style.content === 'normal' || style.display === 'none') return 0;
      return (parseFloat(style.height) || parseFloat(style.lineHeight) || parseFloat(style.fontSize) || 0) +
        (parseFloat(style.marginTop) || 0) + (parseFloat(style.marginBottom) || 0) +
        (parseFloat(style.paddingTop) || 0) + (parseFloat(style.paddingBottom) || 0) +
        (parseFloat(style.borderTopWidth) || 0) + (parseFloat(style.borderBottomWidth) || 0);
    }
    bottom = Math.max(bottom, bodyRect.top + scrollY + pseudoHeight('::before')) + pseudoHeight('::after');
    bottom += (parseFloat(bodyStyle.paddingBottom) || 0) + (parseFloat(bodyStyle.borderBottomWidth) || 0) + (parseFloat(bodyStyle.marginBottom) || 0);
    bottom = Math.max(bottom, fixedBottom);
    var sizing = elementSizing(body);
    if (sizing.explicit) {
      var bodyBottom = bodyRect.bottom + scrollY + (parseFloat(bodyStyle.marginBottom) || 0);
      // A viewport-relative body must not grow its own viewport by its margins.
      if (sizing.viewportRelative) bodyBottom = Math.min(bodyBottom, innerHeight + scrollY);
      bottom = Math.max(bottom, bodyBottom);
    }
    var height = Math.min(1000000, Math.max(1, Math.ceil(bottom)));
    if (height !== lastHeight) {
      lastHeight = height;
      parent.postMessage({ type: 'nucleus-html-preview-height', height: height }, '*');
    }
  }
  function schedule() { if (!timer) timer = setTimeout(measure, 100); }
  var observer = new ResizeObserver(schedule);
  function visit(node, method) {
    if (node.nodeType !== 1) return;
    observer[method](node);
    node.querySelectorAll('*').forEach(function(element) { observer[method](element); });
  }
  var mutations = new MutationObserver(function(records) {
    records.forEach(function(record) {
      record.removedNodes.forEach(function(node) { visit(node, 'unobserve'); });
      record.addedNodes.forEach(function(node) { visit(node, 'observe'); });
    });
    schedule();
  });
  function connect() {
    if (document.documentElement === observedRoot) return;
    observer.disconnect(); mutations.disconnect();
    observedRoot = document.documentElement;
    if (!observedRoot) return;
    visit(observedRoot, 'observe');
    mutations.observe(observedRoot, { childList: true, subtree: true, attributes: true, characterData: true });
    ['load', 'animationstart', 'animationend', 'animationcancel', 'transitionrun', 'transitionend', 'transitioncancel'].forEach(function(name) {
      observedRoot.addEventListener(name, schedule, true);
    });
    addEventListener('resize', schedule);
    schedule();
  }
  if (document.fonts) document.fonts.addEventListener('loadingdone', schedule);
  // document.open() removes listeners and replaces the observed tree. Timers survive it.
  setInterval(function() {
    connect();
    if (document.getAnimations && document.getAnimations().some(function(animation) { return animation.playState === 'running'; })) schedule();
  }, 250);
  connect();
});
</script></body></html>`
