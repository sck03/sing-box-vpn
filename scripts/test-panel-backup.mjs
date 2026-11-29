import assert from "node:assert/strict";
import { JSDOM } from "jsdom";

const dom = new JSDOM(
  '<main></main><dialog id="dialog"></dialog><div id="notice"></div>',
  { url: "https://panel.test/", pretendToBeVisual: true },
);
for (const key of ["window", "document", "Node", "Event", "FormData"])
  globalThis[key] = dom.window[key];
dom.window.HTMLDialogElement.prototype.showModal = function () {
  this.open = true;
};
dom.window.HTMLDialogElement.prototype.close = function () {
  this.open = false;
  this.dispatchEvent(new Event("close"));
};
const { backupCard } = await import("../internal/manage/panel/backup.js");
const { dialogSession } =
  await import("../internal/manage/panel/dialog-session.js");
const { setCSRF } = await import("../internal/manage/panel/api.js");
const tick = () => new Promise((resolve) => setTimeout(resolve, 0));
async function until(check) {
  for (let i = 0; i < 100 && !check(); i++) await tick();
  assert(check(), "workflow did not reach the expected state");
}
const controller = new AbortController();
setCSRF("backup-session");
const card = backupCard({ signal: controller.signal });
document.querySelector("main").append(card);
const file = card.querySelector('[type="file"]');
Object.defineProperty(file, "files", {
  value: [new window.File(["backup"], "review.sbvpn")],
});
card.querySelector('[type="password"]').value = "private-backup-password";
const button = (text) =>
  [...card.querySelectorAll("button")].find(
    (item) => item.textContent === text,
  );
const dialog = document.querySelector("dialog");
let finish;
globalThis.fetch = async () => {
  await new Promise((resolve) => {
    finish = resolve;
  });
  return {
    ok: true,
    json: async () => ({ revision: 3, backup_digest: "a".repeat(64) }),
  };
};
button("预览恢复").click();
await until(() => finish);
const newer = dialogSession();
const input = document.createElement("input");
input.value = "unsaved draft";
newer.replace(input);
finish();
await until(() => !button("预览恢复").disabled);
assert(
  newer.active() && dialog.contains(input),
  "late preview replaced the newer editor",
);
newer.close();

let applies = [],
  lost = true;
globalThis.confirm = () => true;
globalThis.fetch = async (path, options) => {
  assert.equal(path, "/api/restore");
  if (options.body.get("apply") !== "true")
    return {
      ok: true,
      json: async () => ({ revision: 3, backup_digest: "a".repeat(64) }),
    };
  assert.equal(options.body.get("backup_digest"), "a".repeat(64));
  applies.push(options.headers["Idempotency-Key"]);
  if (lost) throw new TypeError("response lost after queueing");
  return { ok: true, json: async () => ({ task_id: 42 }) };
};
button("预览恢复").click();
await until(() => dialog.querySelector("pre"));
dialog.close();
button("应用已预览配置").click();
await until(() => applies.length === 1 && !button("应用已预览配置").disabled);
assert(
  !window.sessionStorage
    .getItem("sbvpn-task-requests")
    .includes("private-backup-password"),
);
lost = false;
button("应用已预览配置").click();
await until(() => applies.length === 2 && !button("应用已预览配置").disabled);
assert(
  applies[0] && applies[0] === applies[1],
  "restore retry changed its request identity",
);
assert.match(document.querySelector("#notice").textContent, /42/);
controller.abort();
setCSRF("");
dom.window.close();
console.log(
  "Backup workflow passed: dialog ownership, preview digest and durable retry identity.",
);
