// Mermaid diagrams (FR-30, AD-9, AD-35): a code block whose language is
// `mermaid`. The diagram is drawn by the self-hosted mermaid package inside
// the opaque-origin /html-preview sandbox, never in the app's document: the
// app only builds the frame's document and reads its bounded reports. Only
// the script's URL is imported here (an asset Vite emits under assets/), so
// mermaid's code loads when a diagram renders and never in the main bundle.
import mermaidScript from 'mermaid/dist/mermaid.min.js?url'

/** Whether a code block's language makes it a Mermaid diagram (case ignored). */
export function isMermaid(language: unknown): boolean {
  return typeof language === 'string' && language.trim().toLowerCase() === 'mermaid'
}

/** The longest error message kept from the frame. */
export const MAX_MERMAID_ERROR = 500

/** What the frame reports about its diagram. */
export type MermaidReport = { ok: true } | { error: string } | { unavailable: true }

/**
 * A message from the diagram frame, checked: the type and exactly one of a
 * rendered diagram, mermaid's error (text, cut to MAX_MERMAID_ERROR) or a
 * script that could not load. Anything else is null.
 */
export function mermaidReport(data: unknown): MermaidReport | null {
  if (!data || typeof data !== 'object' || (data as { type?: unknown }).type !== 'nucleus-mermaid') return null
  const d = data as { ok?: unknown; error?: unknown; unavailable?: unknown }
  if (d.ok === true) return { ok: true }
  if (d.unavailable === true) return { unavailable: true }
  if (typeof d.error === 'string') return { error: d.error.slice(0, MAX_MERMAID_ERROR) || 'This diagram has an error.' }
  return null
}

/** Theme variables read from these tokens; mermaid's base theme derives the rest. */
const THEME_TOKENS: Record<string, string> = {
  background: '--box',
  primaryColor: '--card',
  primaryTextColor: '--ink',
  primaryBorderColor: '--accent',
  secondaryColor: '--kbd',
  secondaryTextColor: '--ink',
  secondaryBorderColor: '--hairline-strong',
  tertiaryColor: '--code-surface',
  tertiaryTextColor: '--ink',
  tertiaryBorderColor: '--hairline-strong',
  mainBkg: '--card',
  nodeBorder: '--accent',
  clusterBkg: '--code-surface',
  clusterBorder: '--hairline-strong',
  lineColor: '--muted',
  textColor: '--ink',
  titleColor: '--ink-title',
  edgeLabelBackground: '--box',
  noteBkgColor: '--kbd',
  noteTextColor: '--ink',
  noteBorderColor: '--hairline-strong',
  actorBkg: '--card',
  actorBorder: '--accent',
  actorTextColor: '--ink',
  signalColor: '--ink-2',
  signalTextColor: '--ink',
  labelBoxBkgColor: '--card',
  labelBoxBorderColor: '--accent',
  labelTextColor: '--ink',
  loopTextColor: '--ink',
  errorBkgColor: '--box',
  errorTextColor: '--danger',
}

export type MermaidTheme = { dark: boolean; fontFamily: string; variables: Record<string, string> }

/**
 * The diagram's theme from the tokens in effect at el (a nested
 * [data-theme] included). Only plain #rrggbb values are passed on, which
 * mermaid can derive shades from; anything else keeps mermaid's own.
 */
export function mermaidTheme(el: Element): MermaidTheme {
  const style = getComputedStyle(el)
  const variables: Record<string, string> = {}
  for (const [name, token] of Object.entries(THEME_TOKENS)) {
    const v = style.getPropertyValue(token).trim()
    if (/^#[0-9a-f]{6}$/i.test(v)) variables[name] = v
  }
  const fontFamily = style.getPropertyValue('--font-ui').trim()
  const dark = el.closest('[data-theme]')?.getAttribute('data-theme') === 'dark'
  return { dark, fontFamily, variables }
}

/** JSON safe inside a <script> element: nothing in it can close the element or start markup. */
export function scriptJSON(value: unknown): string {
  return JSON.stringify(value)
    .replace(/</g, '\\u003c')
    .replace(/>/g, '\\u003e')
    .replace(/&/g, '\\u0026')
    .replace(/\u2028/g, '\\u2028')
    .replace(/\u2029/g, '\\u2029')
}

/** Where the frame loads mermaid from: this app's own asset, as an absolute URL (the frame has no origin of its own). */
export function mermaidScriptURL(base: string = window.location.href): string {
  return new URL(mermaidScript, base).href
}

/**
 * The frame's whole document for one diagram: it loads mermaid from
 * scriptURL, renders source with securityLevel strict, shows the SVG, and
 * posts `{type: 'nucleus-mermaid', ok: true}` or `{type: 'nucleus-mermaid',
 * error}` (mermaid's message, cut short) to the parent, or `unavailable`
 * when the script does not load. Everything variable is in one JSON
 * payload, escaped so the source cannot leave its script element.
 */
export function mermaidDocument(source: string, opts: { scriptURL: string; theme?: MermaidTheme }): string {
  const theme = opts.theme ?? { dark: false, fontFamily: '', variables: {} }
  const payload = scriptJSON({
    source,
    script: opts.scriptURL,
    max: MAX_MERMAID_ERROR,
    config: {
      startOnLoad: false,
      securityLevel: 'strict',
      theme: 'base',
      darkMode: theme.dark,
      suppressErrorRendering: true,
      ...(theme.fontFamily ? { fontFamily: theme.fontFamily } : {}),
      themeVariables: { ...theme.variables, darkMode: theme.dark, ...(theme.fontFamily ? { fontFamily: theme.fontFamily } : {}) },
    },
  })
  return `<!doctype html><html><head><meta charset="utf-8"><style>
html,body{margin:0;padding:0;background:transparent}
body{padding:12px 16px;overflow:hidden}
#diagram{display:flex;justify-content:center}
#diagram svg{max-width:100%;height:auto}
</style></head><body><div id="diagram"></div><script>
(function () {
  var p = ${payload};
  function post(m) { m.type = 'nucleus-mermaid'; parent.postMessage(m, '*'); }
  function run() {
    var m = window.mermaid;
    if (!m || typeof m.render !== 'function') { post({ unavailable: true }); return; }
    try {
      m.initialize(p.config);
      m.render('nucleus-mermaid-svg', p.source).then(function (r) {
        document.getElementById('diagram').innerHTML = r.svg;
        post({ ok: true });
      }, fail);
    } catch (e) { fail(e); }
  }
  function fail(e) {
    var text = String((e && (e.message || e.str)) || e || '');
    post({ error: text.slice(0, p.max) });
  }
  var s = document.createElement('script');
  s.src = p.script;
  s.onload = run;
  s.onerror = function () { post({ unavailable: true }); };
  document.head.appendChild(s);
})();
</script></body></html>`
}
