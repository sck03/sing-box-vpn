import {
  taskRequest,
  settleTaskRequest,
  setTaskRequestSession,
} from "./task-requests.js";

/** @typedef {import("./contracts.js").APIError} ErrorDetail */
export class RequestError extends Error {
  /** @param {string} message @param {number} status @param {ErrorDetail} [detail] */
  constructor(message, status, detail) {
    super(message);
    this.name = "RequestError";
    this.status = status;
    this.code = detail?.code || "http_error";
    this.field = detail?.field;
    this.retryable = detail?.retryable === true;
  }
}
let csrf = "";

/** @param {RequestError | Error} error */
export function errorMessage(error) {
  if (error instanceof RequestError) {
    if (error.code === "revision_conflict")
      return "服务器内容已更新。请保留当前修改，重新载入并核对后保存。";
    if (error.code === "unauthorized") return "登录已失效，请重新登录。";
    return (
      error.message +
      (error.retryable ? " 可稍后重试；提交前请先确认上一次操作结果。" : "")
    );
  }
  return error.message;
}
let sessionGeneration = 0;
let sessionRequests = new AbortController();
// Completed workflow results live for this authenticated session, not a page.
export const sessionSignal = () => sessionRequests.signal;
/** @param {string | null | undefined} value */
export function setCSRF(value) {
  sessionRequests.abort();
  sessionRequests = new AbortController();
  sessionGeneration++;
  csrf = value || "";
  setTaskRequestSession(csrf);
}
/**
 * @param {string} path
 * @param {unknown} [body]
 * @param {{blob?: boolean, signal?: AbortSignal, timeout?: number}} [options]
 */
export async function api(
  path,
  body,
  {
    blob = false,
    signal,
    timeout = ["/api/backup", "/api/restore"].includes(path)
      ? 180000
      : body === undefined
        ? 15000
        : 120000,
  } = {},
) {
  const generation = sessionGeneration;
  const requestSignal = AbortSignal.any([
    sessionRequests.signal,
    AbortSignal.timeout(timeout),
    ...(signal ? [signal] : []),
  ]);
  const multipart = body instanceof FormData;
  const serialized =
    body === undefined || multipart ? undefined : JSON.stringify(body);
  const fingerprint =
    multipart && path === "/api/restore" && body.get("apply") === "true"
      ? JSON.stringify({
          backup_digest: body.get("backup_digest"),
          password: body.get("password"),
          revision: body.get("revision"),
        })
      : serialized;
  const pendingSubmission = taskRequest(path, fingerprint);
  const submission = pendingSubmission ? await pendingSubmission : undefined;
  requestSignal.throwIfAborted();
  const response = await fetch(path, {
    method: body === undefined ? "GET" : "POST",
    credentials: "same-origin",
    signal: requestSignal,
    headers:
      body === undefined
        ? {}
        : multipart
          ? {
              "X-CSRF-Token": csrf,
              ...(submission ? { "Idempotency-Key": submission.id } : {}),
            }
          : {
              "Content-Type": "application/json",
              "X-CSRF-Token": csrf,
              ...(submission ? { "Idempotency-Key": submission.id } : {}),
            },
    body: body === undefined ? undefined : multipart ? body : serialized,
  });
  const stale = () => {
    requestSignal.throwIfAborted();
    if (generation !== sessionGeneration)
      throw new DOMException("会话已更改", "AbortError");
  };
  stale();
  if (!response.ok) {
    const text = (await response.text()).trim();
    let detail;
    try {
      detail = JSON.parse(text).error;
    } catch {}
    const error = new RequestError(
      detail?.message || text || `HTTP ${response.status}`,
      response.status,
      detail,
    );
    stale();
    if (
      response.status >= 400 &&
      response.status < 500 &&
      response.status !== 408 &&
      response.status !== 429
    )
      settleTaskRequest(submission);
    throw error;
  }
  const value = await (blob ? response.blob() : response.json());
  stale();
  if (
    submission &&
    (!Number.isSafeInteger(value?.task_id) || value.task_id < 1)
  )
    throw new RequestError("任务响应无效，请重试以确认原任务", 502);
  settleTaskRequest(submission);
  return value;
}

/** @template {keyof import("./contracts.js").QueryResponses} Path
 * @param {Path} path @param {AbortSignal} [signal] @param {typeof api} [request]
 * @returns {Promise<import("./contracts.js").QueryResponses[Path]>} */
export const query = (path, signal, request = api) =>
  request(path, undefined, { signal });
/** @template {keyof import("./contracts.js").MutationContracts} Path
 * @param {Path} path @param {import("./contracts.js").MutationContracts[Path]["input"]} input
 * @param {AbortSignal} [signal] @param {typeof api} [request]
 * @returns {Promise<import("./contracts.js").MutationContracts[Path]["result"]>} */
export const mutate = (path, input, signal, request = api) =>
  request(path, input, { signal });

/** @param {import("./contracts.js").ConfigurationSave} input
 * @returns {Promise<import("./contracts.js").QueuedTask>} */
export const saveConfiguration = (input) => mutate("/api/config", input);
/** @param {import("./contracts.js").TaskCommand} input
 * @returns {Promise<import("./contracts.js").QueuedTask>} */
export const submitTask = (input) => mutate("/api/tasks", input);
/** @param {number} id @param {AbortSignal} [signal]
 * @returns {Promise<import("./contracts.js").Task>} */
export const getTask = (id, signal) =>
  api("/api/tasks/detail?id=" + id, undefined, { signal });
/** @param {number} [before] @param {AbortSignal} [signal]
 * @returns {Promise<import("./contracts.js").TaskPage>} */
export const getTasks = (before = 0, signal) =>
  api("/api/tasks?before=" + before + "&limit=50", undefined, { signal });
/** @param {AbortSignal} [signal]
 * @returns {Promise<import("./contracts.js").OverviewSnapshot>} */
export const getOverview = (signal) => query("/api/overview", signal);
/** @param {AbortSignal} [signal] @param {typeof api} [request]
 * @returns {Promise<import("./contracts.js").SubscriptionStatusResponse>} */
export const getSubscriptionStatus = (signal, request = api) =>
  query("/api/subscriptions/status", signal, request);
/** @param {AbortSignal} [signal] @param {typeof api} [request]
 * @returns {Promise<import("./contracts.js").CertificateStatus[]>} */
export const getCertificates = (signal, request = api) =>
  query("/api/certificates", signal, request);
/** @param {import("./contracts.js").CertificateImport} input @param {AbortSignal} [signal]
 * @returns {Promise<import("./contracts.js").CertificateAsset>} */
export const importCertificate = (input, signal) =>
  mutate("/api/certificates", input, signal);
/** @param {import("./contracts.js").CertificatePreparation} input @param {AbortSignal} [signal]
 * @returns {Promise<import("./contracts.js").CertificateAsset>} */
export const prepareCertificate = (input, signal) =>
  mutate("/api/certificates/prepare", input, signal);
/** @param {Blob} blob @param {string} name */
export function download(blob, name) {
  const url = URL.createObjectURL(blob),
    link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 5000);
}
/** @param {File} file @param {string} password @param {number} [revision] @param {string} [digest] */
export function restoreForm(file, password, revision, digest) {
  if (file.size > 96 * 1024 * 1024) throw new Error("备份文件超过 96 MiB");
  const form = new FormData();
  form.set("backup", file);
  form.set("password", password);
  if (revision !== undefined) {
    if (!digest || !/^[a-f0-9]{64}$/.test(digest))
      throw new Error("请重新预览当前备份");
    form.set("backup_digest", digest);
    form.set("revision", String(revision));
    form.set("apply", "true");
  }
  return form;
}

/** @param {boolean} [check] @param {AbortSignal} [signal]
 * @returns {Promise<import("./contracts.js").ProgramStatus>} */
export const getProgram = (check = false, signal) =>
  api("/api/program" + (check ? "?check=true" : ""), undefined, {
    signal,
    timeout: 45000,
  });
/** @param {import("./contracts.js").SubscriptionTemplateImport} input @param {AbortSignal} [signal]
 * @returns {Promise<import("./contracts.js").SubscriptionTemplateImportResult>} */
export const previewTemplateImport = (input, signal) =>
  api("/api/subscription-templates/import", input, { signal });
/** @param {string} id @param {string} scope @param {AbortSignal} [signal] @param {typeof api} [request]
 * @returns {Promise<import("./contracts.js").SubscriptionAccountOutputOption[]>} */
export const getAccountOutputs = (id, scope, signal, request = api) =>
  request(
    "/api/accounts/outputs?id=" +
      encodeURIComponent(id) +
      "&scope=" +
      encodeURIComponent(scope || ""),
    undefined,
    { signal },
  );
/** @param {import("./contracts.js").AccountExportRequest} input @param {typeof api} [request]
 * @returns {Promise<import("./contracts.js").AccountExportResponse>} */
export const exportAccount = (input, request = api) =>
  mutate("/api/accounts/export", input, undefined, request);
/** @param {string} id @param {AbortSignal} [signal] @param {typeof api} [request]
 * @returns {Promise<import("./contracts.js").AccountPortOption[]>} */
export const getAccountPorts = (id, signal, request = api) =>
  request("/api/accounts/ports?id=" + encodeURIComponent(id), undefined, {
    signal,
  });
/** @param {AbortSignal} [signal] @param {typeof api} [request]
 * @returns {Promise<import("./contracts.js").GatewayStatus>} */
export const getGatewayStatus = (signal, request = api) =>
  request("/api/gateway?resource=status", undefined, { signal });
/** @param {string} id @param {AbortSignal} [signal] @param {typeof api} [request]
 * @returns {Promise<import("./contracts.js").AccountSummary>} */
export const getAccount = (id, signal, request = api) =>
  request("/api/accounts/detail?id=" + encodeURIComponent(id), undefined, {
    signal,
  });
/** @param {boolean} secret @param {AbortSignal} [signal]
 * @returns {Promise<import("./contracts.js").ConfigurationState>} */
export const getConfiguration = (secret, signal) =>
  query(secret ? "/api/config" : "/api/state", signal);

/** @param {import("./contracts.js").PlatformConfig} config @param {AbortSignal} [signal] @param {typeof api} [request]
 * @returns {Promise<import("./contracts.js").ConfigurationPreview>} */
export const previewConfiguration = (config, signal, request = api) =>
  mutate("/api/config/preview", config, signal, request);
/** @param {import("./contracts.js").OutputPreviewRequest} input @param {AbortSignal} [signal] @param {typeof api} [request]
 * @returns {Promise<import("./contracts.js").OutputPreview>} */
export const previewOutput = (input, signal, request = api) =>
  mutate("/api/config/preview-output", input, signal, request);
