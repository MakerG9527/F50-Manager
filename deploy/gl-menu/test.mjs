import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
const src = readFileSync(new URL("view.js", import.meta.url), "utf8");
const menu = JSON.parse(readFileSync(new URL("f50manager.json", import.meta.url)));
assert.equal(menu.level, 1);
assert.equal(menu.view, "f50manager");
for (const hostname of ["192.168.11.1", "10.0.0.3", "public.example", "192.168.1.1.example", "8.8.8.8"]) {
  const links = [];
  const component = runInNewContext(src, {window:{location:{hostname}}});
  component.render((tag, options) => { if (tag === "a") links.push(options.attrs); });
  const base = "http://" + hostname;
  assert.deepEqual(links.map(l => l.href), hostname.endsWith(".1") || hostname.endsWith(".3")
    ? [base + ":8090/", base + ":8091/index.html#smslist", base + ":8088/index.html"] : []);
  assert.ok(links.every(l => l.target === "_blank" && l.rel === "noopener noreferrer"));
}
console.log("F50 links OK");

const form = { submit() { this.sent = true; }, remove() { this.removed = true; } };
const document = {
  createElement(tag) { assert.equal(tag, "form"); return form; },
  body: { appendChild(f) { assert.equal(f, form); } }
};
const component = runInNewContext(src, { URL, document, window: {location:{hostname:"10.0.0.3"}} });
const entries = [];
component.render((tag, options) => { if (tag === "a") entries.push(options); });
let prevented = false;
entries[0].on.click({currentTarget:entries[0].attrs, preventDefault(){prevented=true;}});
assert.ok(prevented && form.sent && form.removed);
assert.equal(form.action,"http://10.0.0.3:8090/gl-login");
assert.equal(form.method,"post");
assert.equal(form.rel,"noopener");
assert.equal(form.target,"_blank");
assert.ok(!entries[1].on.click && !entries[2].on.click);
console.log("F50 SSO form OK");

const redirect = readFileSync(new URL("return.js", import.meta.url), "utf8");
function simulate(...route) {
  const jumps = [], handlers = {}, timers = [];
  const location = { hash: route.shift(), replace(dest) { jumps.push(dest); } };
  const window = {
    addEventListener(type, fn) { handlers[type] = fn; },
    removeEventListener(type) { delete handlers[type]; },
  };
  runInNewContext(redirect, {window, location, setTimeout(fn) { timers.push(fn); }});
  for (const hash of route) {
    location.hash = hash;
    handlers.hashchange?.();
  }
  timers.forEach(fn => fn());
  return jumps;
}
assert.deepEqual(simulate("#smslist", "#login", "#login", "#home"), ["/index.html?inbox=1#smslist"]);
assert.deepEqual(simulate("#smslist", "#login"), []);
assert.deepEqual(simulate("#smslist", "#home"), []);
assert.deepEqual(simulate("#smslist", "#login", "#home", "#network"), []);
assert.deepEqual(simulate("#smslist", "#login", "#change_password", "#home"), []);
assert.deepEqual(simulate("", "#login", "#home"), []);
console.log("SMS navigation OK");
