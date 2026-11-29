import { api } from "./api.js";
import { backupCard } from "./backup.js";
import { loadResult } from "./details.js";
import { historyControls, journalCard } from "./log-maintenance.js";
import { taskHistory } from "./tasks.js";
import { capabilities } from "./capabilities.js";
import { workspace } from "./workspace.js";
import { programCard } from "./program.js";
import { card, row, button, help } from "./ui.js";
export async function maintenance(ctx) {
  async function logsAndTasks() {
    const metadata = await capabilities(ctx.request || api);
    const tasks = await taskHistory(
      ctx,
      ctx.session.role === "admin" ? "logs" : undefined,
    );
    const logs = journalCard(metadata.services || [], ctx);
    const history =
      ctx.session.role === "admin" ? await historyControls(ctx) : null;
    return [tasks, ...(history ? [history] : []), logs];
  }
  if (ctx.session.role === "operator") return logsAndTasks();
  const backup = () => backupCard(ctx);
  const upgrade = () => programCard(ctx);
  const network = () =>
    card(
      "高级网络设置",
      help(
        "仅在内核已支持 BBR 时写入项目拥有的 sysctl 文件。FQ / BBR 的实际收益取决于网络，不保证提升速度。",
      ),
      row(
        button("查看当前值", async () =>
          loadResult("当前内核网络设置", "/api/network", ctx.signal),
        ),
        button("启用 BBR + FQ", () =>
          ctx.task({ operation: "bbr", value: "enable" }),
        ),
        button("恢复启用前的设置", () =>
          ctx.task({ operation: "bbr", value: "restore" }),
        ),
      ),
    );
  return [
    workspace(
      "maintenance",
      { logs: logsAndTasks, backup, upgrade, network },
      ctx,
    ),
  ];
}
