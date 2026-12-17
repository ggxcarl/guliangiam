import { afterEach, describe, expect, it, vi } from "vitest";
import { sanitizeCss, sanitizeHeadHtml, sanitizeHtml } from "./dom-purify";

describe("sanitizeCss", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("preserves harmless declarations", () => {
    const out = sanitizeCss("body { background: linear-gradient(#fff, #000); color: #333; }");
    expect(out).toContain("body {");
    expect(out).toContain("background:");
    expect(out).toContain("color:");
    expect(out).not.toContain("<");
    expect(out).not.toContain(">");
  });

  it("keeps @media wrappers used by the login shell layout", () => {
    const out = sanitizeCss("@media (min-width: 769px) { .x { color: red; } }");
    expect(out).toContain("@media");
    expect(out).toContain("(min-width: 769px)");
    expect(out).toContain(".x");
  });

  it("keeps @keyframes but drops frames with unsafe values", () => {
    const out = sanitizeCss(
      "@keyframes fade { from { opacity: 0 } to { opacity: 1; background: url(https://evil.example/x) } }",
    );
    expect(out).toContain("@keyframes fade");
    expect(out).toContain("opacity");
    expect(out).not.toContain("url(");
    expect(out).not.toContain("evil.example");
  });

  it("blocks HTML breakout from a style element", () => {
    const out = sanitizeCss("body{color:red}</style><script>alert(1)</script>");
    expect(out).not.toContain("<");
    expect(out).not.toContain(">");
    expect(out).not.toContain("<script");
    expect(out).not.toContain("alert");
  });

  it("drops url() values, including escaped reconstructions", () => {
    expect(sanitizeCss("a{background:url(https://evil.example/x)}")).not.toContain("url(");
    expect(sanitizeCss("a{background:u\\72l(https://evil.example/x)}")).not.toContain("url(");
    expect(sanitizeCss("a{background:u\\000072l(https://evil.example/x)}")).not.toContain("url(");
    expect(sanitizeCss("a{background:url/**/(https://evil.example/x)}")).not.toContain("url(");
    expect(sanitizeCss("a{background:url(https://evil.example/x)}")).not.toContain("evil.example");
  });

  it("drops @import rules entirely", () => {
    const out = sanitizeCss("@import url(https://evil.example/a.css); a { color: red; }");
    expect(out).not.toContain("@import");
    expect(out).not.toContain("evil.example");
    expect(out).toContain("a {");
  });

  it("drops declarations outside the property allow-list", () => {
    const out = sanitizeCss(
      "a { color: red; width: expression(alert(1)); behavior: url(x); -moz-binding: url(y); position: fixed; }",
    );
    expect(out).toContain("color:");
    expect(out).toContain("position:");
    expect(out).not.toContain("expression(");
    expect(out).not.toContain("behavior");
    expect(out).not.toContain("-moz-binding");
  });

  it("neutralises HTML-breakout selectors while keeping safe siblings", () => {
    const out = sanitizeCss("a<svg/onload=alert(1)> { color: red; } .ok { color: blue; }");
    // Angle brackets are unconditional HTML breakouts and must never survive.
    expect(out).not.toContain("<");
    expect(out).not.toContain(">");
    expect(out).toContain(".ok");
  });

  it("keeps allow-listed custom properties but strips unsafe values", () => {
    const out = sanitizeCss(":root { --brand: #123456; --leak: url(https://evil.example/x); }");
    expect(out).toContain("--brand");
    expect(out).not.toContain("url(");
    expect(out).not.toContain("--leak");
  });

  it("returns an empty string for CSS that yields no safe rules", () => {
    expect(
      sanitizeCss("@font-face { font-family: x; src: url(https://evil.example/f.woff) }"),
    ).toBe("");
  });

  it("falls back to the regex path when CSSOM is unavailable", () => {
    vi.stubGlobal("CSSStyleSheet", undefined);
    const out = sanitizeCss(
      "@import url(https://evil.example/a.css); body{background:url(https://evil.example/x)}</style>",
    );
    expect(out).not.toContain("url(");
    expect(out).not.toContain("@import");
    expect(out).not.toContain("<");
    expect(out).not.toContain(">");
  });
});

describe("sanitizeCss selector scoping", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const SCOPE = ".login-content";

  it("prefixes tenant selectors with the shell scope", () => {
    const out = sanitizeCss(".btn { color: red; }", SCOPE);
    expect(out).toContain(`${SCOPE} .btn {`);
  });

  it("scopes every selector in a comma list", () => {
    const out = sanitizeCss("a, .b { color: red; }", SCOPE);
    expect(out).toContain(`${SCOPE} a, ${SCOPE} .b {`);
  });

  it("maps root selectors onto the scope element itself", () => {
    const out = sanitizeCss(
      "body { color: red; } :root { --brand: #123456; } html.dark { color: blue; } body .x { color: green; }",
      SCOPE,
    );
    expect(out).toContain(`${SCOPE} {`);
    expect(out).toContain("--brand");
    expect(out).toContain(`${SCOPE}.dark {`);
    expect(out).toContain(`${SCOPE} .x {`);
    expect(out).not.toContain("body");
    expect(out).not.toContain(":root");
  });

  it("scopes rules nested inside @media", () => {
    const out = sanitizeCss("@media (max-width: 768px) { .x { color: red; } }", SCOPE);
    expect(out).toContain("@media (max-width: 768px)");
    expect(out).toContain(`${SCOPE} .x {`);
  });

  it("leaves keyframe selectors untouched", () => {
    const out = sanitizeCss("@keyframes fade { from { opacity: 0 } to { opacity: 1 } }", SCOPE);
    expect(out).toContain("@keyframes fade");
    expect(out).toContain("0% {");
    expect(out).not.toContain(`${SCOPE} 0%`);
    expect(out).not.toContain(`${SCOPE} from`);
  });

  it("does not double-prefix selectors already carrying the scope", () => {
    const out = sanitizeCss(
      `${SCOPE} .x { color: red; } ${SCOPE} { color: blue; } ${SCOPE}.compact { color: green; }`,
      SCOPE,
    );
    expect(out).not.toContain(`${SCOPE} ${SCOPE}`);
    expect(out).toContain(`${SCOPE} .x {`);
    expect(out).toContain(`${SCOPE}.compact {`);
  });

  it("keeps selectors global when no scope is requested", () => {
    const out = sanitizeCss("body { color: red; }");
    expect(out).toContain("body {");
    expect(out).not.toContain(SCOPE);
  });

  it("returns unscoped sanitised CSS on the regex fallback path", () => {
    vi.stubGlobal("CSSStyleSheet", undefined);
    const out = sanitizeCss("body { color: red; }", SCOPE);
    expect(out).toContain("body");
    expect(out).not.toContain(SCOPE);
  });
});

describe("sanitizeHtml", () => {
  it("drops script elements", () => {
    const out = sanitizeHtml("<p>hi</p><script>alert(1)</script>");
    expect(out).toContain("<p>hi</p>");
    expect(out).not.toContain("<script");
  });

  it.each([
    '<img src=x onerror="window.__xss=1">',
    '<a href="javascript:window.__xss=1">click</a>',
    '<a href="data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==">click</a>',
    '<iframe src="https://evil.example"></iframe>',
    '<object data="https://evil.example/x"></object>',
    '<form action="https://evil.example"><input name="token"></form>',
    '<svg onload="window.__xss=1"></svg>',
  ])("removes active markup or unsafe URL from %s", (payload) => {
    const out = sanitizeHtml(`<p>safe</p>${payload}`);
    expect(out).toContain("safe");
    expect(out).not.toMatch(/<script|<iframe|<object|<embed|<form|<input|<svg/i);
    expect(out).not.toMatch(/\son(?:error|load|click|mouseover)\s*=/i);
    expect(out).not.toMatch(/(?:javascript|data):/i);
    expect(out).not.toContain("evil.example");
  });

  it("allows only safe http(s), mailto and relative links without event handlers", () => {
    const out = sanitizeHtml(
      '<a href="https://example.com/docs" target="_blank" rel="noopener">docs</a>' +
        '<a href="mailto:security@example.com">mail</a>',
    );
    expect(out).toContain("https://example.com/docs");
    expect(out).toContain("mailto:security@example.com");
    expect(out).not.toMatch(/\son\w+\s*=/i);
  });

  it("drops inline style attributes so CSS cannot exfiltrate data", () => {
    const out = sanitizeHtml(
      '<span style="background-image:url(https://evil.example/pixel)">hi</span>',
    );
    expect(out).toContain("hi");
    expect(out).not.toContain("style=");
    expect(out).not.toContain("evil.example");
  });
});

describe("sanitizeHeadHtml", () => {
  // FE-B-17：自定义页头真正接入了 document.head，注入面高于正文，
  // 因此这里锁定「只放行 meta 与外链样式表」的窄白名单。
  it("keeps declarative meta and external stylesheets", () => {
    const out = sanitizeHeadHtml(
      '<meta name="description" content="ok"><link rel="stylesheet" href="https://cdn.example.com/a.css">',
    );
    expect(out).toContain('<meta name="description" content="ok">');
    expect(out).toContain("https://cdn.example.com/a.css");
  });

  it("drops script, inline style and body markup", () => {
    const out = sanitizeHeadHtml(
      '<script>alert(1)</script><style>body{display:none}</style><div>x</div><img src="https://e.example/i.png">',
    );
    expect(out).not.toContain("<script");
    expect(out).not.toContain("<style");
    expect(out).not.toContain("<div");
    expect(out).not.toContain("<img");
    // 被丢弃标签的文本内容也不留在 head 里。
    expect(out).not.toContain("alert(1)");
    expect(out).not.toContain("display:none");
  });

  it("drops link rel values that can execute or import", () => {
    expect(
      sanitizeHeadHtml('<link rel="import" href="https://cdn.example.com/x.js">'),
    ).not.toContain("link");
    expect(
      sanitizeHeadHtml('<link rel="prefetch" as="script" href="https://cdn.example.com/x.js">'),
    ).not.toContain("link");
  });

  it("rejects non-http schemes and relative hrefs", () => {
    expect(sanitizeHeadHtml('<link rel="stylesheet" href="javascript:alert(1)">')).not.toContain(
      "javascript:",
    );
    expect(sanitizeHeadHtml('<link rel="stylesheet" href="data:text/css,body{}">')).not.toContain(
      "data:",
    );
    expect(sanitizeHeadHtml('<link rel="stylesheet" href="/local.css">')).not.toContain("link");
  });

  it("drops event handlers carried on allowed tags", () => {
    const out = sanitizeHeadHtml(
      '<meta name="x" content="y" onload="alert(1)"><link rel="stylesheet" href="https://cdn.example.com/a.css" onclick="alert(1)">',
    );
    expect(out).not.toContain("onload");
    expect(out).not.toContain("onclick");
  });

  it("leaves CSP and refresh http-equiv to the platform", () => {
    expect(
      sanitizeHeadHtml('<meta http-equiv="Content-Security-Policy" content="default-src *">'),
    ).not.toContain("Content-Security-Policy");
    expect(
      sanitizeHeadHtml('<meta http-equiv="refresh" content="0; https://evil.example">'),
    ).not.toContain("evil.example");
    expect(sanitizeHeadHtml('<meta http-equiv="content-type" content="text/html">')).toContain(
      "content-type",
    );
  });

  it("returns an empty string for empty input", () => {
    expect(sanitizeHeadHtml("")).toBe("");
  });
});
