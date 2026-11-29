// Current core listable fields accept a scalar or an array. Normalize only the
// control's working value; an untouched field retains its original JSON shape.
/** @param {unknown} value */
export function listValues(value) {
  return [
    ...new Set(
      (value == null ? [] : Array.isArray(value) ? value : [value]).map(String),
    ),
  ];
}

// DNS resolver fields accept a tag or sing-box's structured resolver options.
/** @param {string} text
 * @returns {string | {server: string, [key: string]: unknown}} */
export function resolverValue(text) {
  const value = text.trim();
  if (!value.startsWith("{")) return value;
  let resolver;
  try {
    resolver = JSON.parse(value);
  } catch {
    throw new Error("解析器高级配置需要有效的 JSON 对象");
  }
  if (
    !resolver ||
    typeof resolver.server !== "string" ||
    !resolver.server.trim()
  )
    throw new Error("解析器高级配置需要非空的 server DNS tag");
  return resolver;
}
