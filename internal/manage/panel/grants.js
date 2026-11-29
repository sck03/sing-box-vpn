import { api } from "./api.js";
import { grantPage, revokeGrant } from "./grant-api.js";
import { reissueShareResult } from "./sharing.js";
import { observeStatus } from "./status-observer.js";
import { el, card, help, button, remoteTable, date, badge } from "./ui.js";

const states = {
  active: "有效",
  revoked: "已撤销",
  expired: "已到期",
  exhausted: "次数用尽",
};

export async function grants(ctx) {
  const request = ctx.request || api;
  const list = await remoteTable(
    [
      { key: "id", label: "链接 ID" },
      {
        label: "权益 / 输出",
        value: (g) => g.account_id || (g.outputs || []).join(", "),
      },
      {
        label: "下载次数",
        value: (g) => `${g.downloads} / ${g.max_downloads ?? "不限"}`,
      },
      { label: "下载到期", value: (g) => date(g.expires_at) },
      {
        label: "状态",
        value: (g) => states[g.state] || "未知",
        render: (g) =>
          badge(
            states[g.state] || "未知",
            g.state === "active" ? "good" : "warn",
          ),
      },
    ],
    (params, signal) => grantPage(params, signal, request),
    (g) => [
      ...(g.state === "active"
        ? [
            button("重新签发", async () => {
              if (
                confirm(
                  "重新签发后旧分享地址立即失效，下载次数、到期时间和权益保持不变。是否继续？",
                )
              ) {
                await reissueShareResult(g, ctx);
              }
            }),
          ]
        : []),
      button(
        "撤销",
        async () => {
          if (
            confirm("撤销后此链接不能再下载。已经下载的代理配置仍受权益限制。")
          ) {
            await revokeGrant(g.id, ctx.workflowRequest || request);
            await observer.refresh();
          }
        },
        "danger",
      ),
    ],
    { signal: ctx.signal, rowKey: (g) => g.id },
  );
  // Keep query, pagination and focus while downloads/expiry change in the background.
  const observer = observeStatus(ctx, () => list.refresh());
  return [
    card(
      "分享链接",
      help(
        "直接选择权益创建订阅链接，期限和流量在「权益与用量」统一管理。完整链接只展示一次；地址丢失或创建结果不确定时，可找到对应记录重新签发，旧地址立即失效。撤销可阻止后续下载。",
      ),
      el(
        "a",
        { href: "#accounts", class: "download-link" },
        "选择可用权益创建分享",
      ),
      list,
    ),
  ];
}
