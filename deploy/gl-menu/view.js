// GL.iNet loads the final expression as a Vue 2 component.
(function () {
  const paths = [
    [8090, "/"],
    [8091, "/index.html#smslist"],
    [8088, "/index.html"]
  ];
  function signIn(event) {
    if (event.button || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    const form = document.createElement("form");
    form.action = new URL("/gl-login", event.currentTarget.href).href;
    form.method = "post";
    form.target = "_blank";
    form.rel = "noopener";
    document.body.appendChild(form);
    try { form.submit(); } finally { form.remove(); }
  }
  const icons = [
    "M2 7h20v13H2z M2 7V4h7l3 3",
    "M3 4h18v13H9l-5 4v-4H3z M7 9h10 M7 13h6",
    "M13 4h7v7 M20 4L10 14 M10 5H4v15h15v-6"
  ];
  const css = [
    ".f50panel{max-width:1000px;margin:20px auto;padding:0 16px;text-align:left;color:var(--text-normal,inherit)}",
    ".f50panel h2{font-size:20px;font-weight:500;margin:0 0 18px}",
    ".f50panel section{background:var(--background-card,rgba(128,140,155,.045));border:1px solid rgba(128,140,155,.22);border-radius:8px;overflow:hidden}",
    ".f50panel a{display:flex;align-items:center;gap:16px;color:inherit;text-decoration:none;padding:23px 24px;transition:background .15s}",
    ".f50panel a+a{border-top:1px solid rgba(128,140,155,.19)}.f50panel a span{min-width:0;white-space:normal;overflow-wrap:anywhere}.f50panel small{white-space:normal}.f50panel a:hover{text-decoration:none}",
    ".f50panel a:hover,.f50panel a:focus-visible{background:rgba(30,155,195,.09)}",
    ".f50panel a:focus-visible{outline:2px solid var(--primary,#167fa5);outline-offset:-3px}",
    ".f50panel b{font-size:16px;font-weight:500;line-height:1.5}",
    ".f50panel small,.f50panel p{display:block;margin:5px 0 0;color:var(--text-weak,inherit);line-height:1.6;font-size:13px;opacity:.88}",
    ".f50panel p{margin-top:14px}",
    ".f50panel svg{width:24px;height:24px;flex:none;color:var(--primary,#128ab2)}",
    ".f50panel svg:last-child{width:17px;margin-left:auto}",
    "@media(max-width:600px){.f50panel{padding:0 6px}.f50panel a{padding:18px 12px;gap:12px}}"
  ].join("");
  return {
    name: "F50Manager",
    render(h) {
      const en = !String(this.$i18n && this.$i18n.locale || "zh").startsWith("zh");
      const labels = en ? [
        ["File manager", "Browse internal storage and the microSD card in F50 Manager."],
        ["Messages", "Open the inbox in the F50 web interface."],
        ["F50 web interface", "Manage the device and mobile network."]
      ] : [
        ["文件管理", "在 F50 Manager 中浏览内置存储和 TF 卡，上传或下载文件。"],
        ["查看短信", "登录 F50 后自动进入收件箱。"],
        ["原生后台", "查看设备状态，管理移动网络和 F50 设置。"]
      ];
      const icon = d => h("svg", { attrs: { viewBox: "0 0 24 24", fill: "none", stroke: "currentColor",
        "stroke-width": 1.7, "stroke-linejoin": "round", "stroke-linecap": "round", "aria-hidden": "true" } },
        [h("path", { attrs: { d } })]);
      const host = window.location.hostname;
      const supported = /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(host) &&
        /^\d+\.\d+\.\d+\.\d+$/.test(host);
      return h("div", { class: "f50panel" }, [
        h("style", [css]),
        h("h2", [en ? "F50 Manager" : "F50 管理"]),
        supported ? h("section", paths.map(([port, path], i) =>
          h("a", { key: i, on: i === 0 ? { click: signIn } : {}, attrs: { href: "http://" + host + ":" + port + path,
            target: "_blank", rel: "noopener noreferrer" } }, [
            icon(icons[i]), h("span", [h("b", [labels[i][0]]), h("small", [labels[i][1]])]),
            icon("M6 18L18 6 M7 6h11v11")
          ]))) : null,
        h("p", [supported ? (en ? "File manager uses your router login. The F50 web interface requires a separate login." :
          "文件管理使用路由器管理员登录状态。短信和原生后台仍需登录 F50。") :
          (en ? "Open this panel via the router’s LAN or WireGuard IPv4 address." :
            "请使用路由器的局域网或 WireGuard IPv4 地址打开管理后台。")])
      ]);
    }
  };
})()
