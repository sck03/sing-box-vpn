import { api, download, restoreForm } from "./api.js";
import { loadDialog } from "./dialog-session.js";
import { secretField } from "./secret-field.js";
import { el, card, row, button, help, showResult, notice } from "./ui.js";
export function backupCard(ctx) {
  const file = el("input", {
      type: "file",
      accept: ".sbvpn",
      "aria-label": "选择加密备份",
    }),
    password = el("input", {
      type: "password",
      autocomplete: "new-password",
      "aria-label": "备份口令",
      placeholder: "备份口令（至少 12 字节）",
    });
  let preview = null;
  const matchesSelection = (candidate) =>
    candidate &&
    candidate.backup === file.files[0] &&
    candidate.password === password.value;
  file.addEventListener("change", () => {
    preview = null;
  });
  password.addEventListener("input", () => {
    preview = null;
  });
  return card(
    "全量加密备份与恢复",
    help(
      "备份包含统一数据库、管理员、凭据、账本与证书。在线恢复仅替换配置，保留本机最新权益、账本、管理员和撤销记录。空目录灾难恢复使用维护 CLI，所有权益默认禁用，核对后再启用。",
    ),
    secretField(password),
    row(
      button(
        "下载全量备份",
        async () =>
          download(
            await api(
              "/api/backup",
              { password: password.value },
              { blob: true },
            ),
            "sing-box-vpn.sbvpn",
          ),
        "primary",
      ),
    ),
    file,
    row(
      button("预览恢复", async () => {
        if (!file.files[0]) throw new Error("请选择备份文件");
        const candidate = {
          backup: file.files[0],
          password: password.value,
        };
        preview = null;
        await loadDialog(
          ctx.signal,
          "恢复预览",
          (signal) =>
            api(
              "/api/restore",
              restoreForm(candidate.backup, candidate.password),
              { signal },
            ),
          (result) => {
            if (!matchesSelection(candidate)) return;
            preview = {
              ...candidate,
              revision: result.revision,
              digest: result.backup_digest,
            };
            showResult("恢复预览", result);
          },
        );
      }),
      button(
        "应用已预览配置",
        async () => {
          if (!matchesSelection(preview))
            throw new Error("请先预览当前选择的备份");
          if (
            !confirm(
              "恢复配置并应用到当前运行实例？最新权益、用量与撤销记录将保留。",
            )
          )
            return;
          const candidate = preview;
          const result = await api(
            "/api/restore",
            restoreForm(
              candidate.backup,
              candidate.password,
              candidate.revision,
              candidate.digest,
            ),
          );
          notice("恢复任务 #" + result.task_id + " 已排队");
          if (preview === candidate) preview = null;
        },
        "danger",
      ),
    ),
  );
}
