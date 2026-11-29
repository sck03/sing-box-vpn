import { api, RequestError, sessionSignal } from "./api.js";
import { createShare } from "./account-api.js";
import { reissueGrant } from "./grant-api.js";
import { accountOutputDialog } from "./account-outputs.js";
import { dialogSession } from "./dialog-session.js";
import { $, el, button, row, help, notice } from "./ui.js";
import { retainDialogResult } from "./workflow-results.js";

// Link limits can narrow the entitlement; they never extend its time or quota.
export async function createAccountShare(accounts, ctx) {
  accounts = accounts.filter(
    (a) => !a.download_denial && a.download_scopes?.length,
  );
  if (!accounts.length) throw new Error("请先创建权益并绑定入站。");
  await accountOutputDialog({
    accounts,
    ctx,
    title: "创建账户分享",
    multiple: true,
    fields: [
      {
        key: "expires_at",
        label: "链接到期时间",
        type: "date",
        advanced: true,
        help: "留空则跟随权益；设置后仍受权益有效期限制。",
      },
      {
        key: "max_downloads",
        label: "最多下载次数",
        type: "number",
        min: 1,
        nullable: true,
        advanced: true,
        help: "留空不限次数；达到限制后链接停止下载。",
      },
    ],
    defaults: {
      id: "share-" + crypto.randomUUID().replaceAll("-", ""),
      account_id: accounts[0].id,
      scope: "",
      profiles: ["uri", "base64", "mihomo-provider", "sing-box-nodes"],
      expires_at: null,
      max_downloads: null,
    },
    save: (value, active) =>
      createShareResult(
        value,
        ctx,
        active,
        accounts.find((account) => account.id === value.account_id)?.name ||
          value.account_id,
      ),
  });
}

// Account and compiled-output shares have the same result ownership rules.
export async function createShareResult(value, ctx, active, name = value.id) {
  return completeShare(
    () => createShare(value, ctx.workflowRequest || api),
    ctx,
    active,
    name,
    value.id,
    "分享已创建",
  );
}

export async function reissueShareResult(value, ctx) {
  const authentication = sessionSignal();
  const editor = dialogSession(ctx.signal);
  editor.replace(
    el("h2", {}, "重新签发分享地址"),
    help(
      "正在处理。关闭窗口后，已提交的操作仍会继续；完成后可从页面上方查看结果。",
    ),
    button("关闭", editor.close),
  );
  try {
    await completeShare(
      () => reissueGrant(value.id, ctx.workflowRequest || api),
      ctx,
      editor.active,
      value.id,
      value.id,
      "分享已重新签发",
    );
  } catch (error) {
    if (authentication.aborted) editor.close();
    else if (editor.active()) editor.fail(error);
    else notice(error.message);
  }
}

async function completeShare(submit, ctx, active, name, id, title) {
  const signal = sessionSignal();
  let result;
  try {
    result = await submit();
  } catch (error) {
    if (
      !signal.aborted &&
      (error instanceof TypeError ||
        error.name === "TimeoutError" ||
        (error instanceof RequestError &&
          (error.status >= 500 ||
            error.status === 408 ||
            error.code === "already_exists")))
    ) {
      throw new Error(
        `未取得分享地址，请到「用户与分享 → 分享链接」查找 ${id}。记录存在时可重新签发，旧地址将失效；下载次数和到期时间保持不变。`,
      );
    }
    throw error;
  }
  signal.throwIfAborted();
  const retained = retainDialogResult(
    `${name}：${title}，请保存地址`,
    (clear) => {
      const dialog = $("#dialog");
      const urls = result.user_url ? [result.user_url] : result.urls;
      const address = el(urls.length > 1 ? "textarea" : "input", {
        "aria-label": "分享地址",
        readonly: true,
      });
      address.value = urls.join("\n");
      dialog.replaceChildren(
        el("h2", {}, title),
        help(
          "请保存这个地址。点击完成后无法再次查看完整链接；关闭窗口后仍可从页面上方查看，退出登录后清除。可在「用户与分享 → 分享链接」撤销。",
        ),
        address,
        row(
          button(
            "复制分享地址",
            async () => {
              try {
                await navigator.clipboard.writeText(address.value);
                notice("分享地址已复制");
              } catch {
                address.focus();
                address.select();
                notice("请复制选中的分享地址");
              }
            },
            "primary",
          ),
          button("完成", () => {
            clear();
            dialog.close();
            dialog.replaceChildren();
          }),
          el(
            "a",
            { href: "#grants", onclick: () => dialog.close() },
            "管理分享链接 →",
          ),
        ),
      );
      dialog.showModal();
    },
    signal,
  );
  // Refreshing a page also aborts its dialog requests. Only the editor
  // that submitted this write may replace its dialog or refresh the page.
  if (active() && !ctx.signal?.aborted) {
    retained.show();
    ctx.render();
  }
}
