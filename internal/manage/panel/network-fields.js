// Declarative field schemas keep configuration rules separate from page layout.
const forwarding = ["route", "route-options", "bypass"];
const actionFields = [
  { key: "override_address", label: "改写目标地址", actions: forwarding },
  {
    key: "override_port",
    label: "改写目标端口",
    type: "number",
    min: 1,
    max: 65535,
    actions: forwarding,
  },
  {
    key: "udp_connect",
    label: "UDP 使用连接模式",
    type: "bool",
    actions: forwarding,
    advanced: true,
  },
  {
    key: "udp_timeout",
    label: "UDP 空闲超时",
    help: "例如 5m；留空使用核心默认值。",
    actions: forwarding,
    advanced: true,
  },
  {
    key: "sniffer",
    label: "嗅探协议",
    type: "csv",
    help: "例如 tls,http,quic；留空使用核心默认协议。",
    actions: ["sniff"],
  },
  {
    key: "timeout",
    label: "操作超时",
    help: "例如 300ms 或 5s；留空使用核心默认值。",
    actions: ["sniff", "resolve"],
  },
  {
    key: "server",
    label: "DNS 服务器 tag",
    help: "留空使用默认解析器。",
    actions: ["resolve"],
  },
  {
    key: "strategy",
    label: "解析策略",
    type: "select",
    options: [
      ["", "默认"],
      "prefer_ipv4",
      "prefer_ipv6",
      "ipv4_only",
      "ipv6_only",
    ],
    actions: ["resolve"],
  },
  {
    key: "disable_cache",
    label: "禁用 DNS 缓存",
    type: "bool",
    actions: ["resolve"],
    advanced: true,
  },
  {
    key: "method",
    label: "拒绝方式",
    type: "select",
    options: [["", "默认"], "drop", "reply"],
    actions: ["reject"],
  },
  {
    key: "no_drop",
    label: "始终响应拒绝",
    type: "bool",
    actions: ["reject"],
    advanced: true,
  },
];
export const ruleFields = (inbounds, outbounds, actions) => [
  { key: "domain_suffix", label: "域名后缀", type: "csv" },
  { key: "ip_cidr", label: "IP CIDR", type: "csv" },
  {
    key: "inbound",
    label: "入站入口",
    type: "multiselect",
    options: inbounds,
    help: "留空匹配所有入口；这里是路由筛选条件，不是账户绑定。",
  },
  {
    key: "action",
    label: "动作",
    type: "select",
    default: "route",
    options: actions,
    help: "路由动作来自核心能力目录；高级参数可通过路由 JSON 编辑。",
  },
  {
    key: "outbound",
    label: "出站",
    type: "select",
    options: [["", "默认"], ...outbounds],
    required: (v) => (v.action || "route") === "route",
    visible: (v) => ["route", "bypass"].includes(v.action || "route"),
  },
  ...actionFields.map(({ actions, ...field }) => ({
    ...field,
    visible: (value) => actions.includes(value.action || "route"),
  })),
];
export function cleanRule(value, previous = undefined) {
  for (const key of ["domain_suffix", "ip_cidr", "inbound", "outbound"])
    if (!value[key]?.length) delete value[key];
  // Clear a route target only on an explicit action transition. Advanced actions
  // and omitted defaults must survive an otherwise unchanged structured edit.
  if (
    previous &&
    (previous.action || "route") !== (value.action || "route") &&
    !["route", "bypass"].includes(value.action || "route")
  )
    delete value.outbound;
  const changed =
    previous && (previous.action || "route") !== (value.action || "route");
  for (const { key, actions } of actionFields) {
    if (
      (changed && !actions.includes(value.action || "route")) ||
      value[key] === "" ||
      (Array.isArray(value[key]) && !value[key].length)
    )
      delete value[key];
  }
  if (
    value.action === "route-options" &&
    ![
      "override_address",
      "override_port",
      "network_strategy",
      "fallback_delay",
      "udp_disable_domain_unmapping",
      "udp_connect",
      "udp_timeout",
      "tls_fragment",
      "tls_fragment_fallback_delay",
      "tls_record_fragment",
      "tls_spoof",
      "tls_spoof_method",
    ].some((key) => value[key])
  )
    throw new Error("路由选项至少需要一个参数，例如改写目标端口。");
  return value;
}
export const routeDefaults = { auto_detect_interface: true };
export const routeFields = [
  { key: "final", label: "默认出站 tag", help: "没有规则匹配时使用的出站。" },
  {
    key: "default_domain_resolver",
    label: "默认域名解析器",
    type: "resolver",
    help: '填写 DNS tag 或 JSON，如 {"server":"dns-local","strategy":"prefer_ipv4"}。',
  },
  { key: "auto_detect_interface", label: "自动检测出口网卡", type: "bool" },
  {
    key: "default_interface",
    label: "默认网卡",
    visible: (v) => !v.auto_detect_interface,
  },
];
export const dnsFields = [
  { key: "final", label: "默认 DNS tag" },
  {
    key: "strategy",
    label: "解析策略",
    type: "select",
    options: [
      ["", "默认"],
      "prefer_ipv4",
      "prefer_ipv6",
      "ipv4_only",
      "ipv6_only",
    ],
  },
  { key: "disable_cache", label: "禁用 DNS 缓存", type: "bool" },
  { key: "disable_expire", label: "保留已过期缓存", type: "bool" },
];
export const vpnProfileFields = (protocols) => [
  ...protocols.map((protocol) => ({
    key: "ports." + protocol,
    label: protocol + " 端口",
    type: "number",
    min: 1,
    max: 65535,
  })),
  { key: "reality_sni", label: "Reality SNI" },
  { key: "tls_sni", label: "TLS SNI" },
  { key: "vmess_tls", label: "VMess 启用 TLS", type: "bool" },
  { key: "ws_path", label: "WebSocket 路径" },
  { key: "handshake_host", label: "Reality 握手域名" },
  {
    key: "handshake_port",
    label: "Reality 握手端口",
    type: "number",
    min: 1,
    max: 65535,
  },
  {
    key: "hopping",
    label: "Hy2 跳跃端口",
    type: "csv",
    help: "例如 30000:30100。",
  },
  { key: "tuic_ports", label: "TUIC 转发端口", type: "csv" },
];
export const gatewayFields = (limits) => [
  {
    key: "allow_asns",
    label: "允许的 ASN（逗号分隔，留空不限）",
    type: "numbers",
    wide: true,
  },
  {
    key: "mode",
    label: "选择策略",
    type: "select",
    options: [
      ["sticky", "优先保持当前出口"],
      ["fixed", "固定服务器"],
    ],
  },
  {
    key: "fixed_host",
    label: "固定服务器（留空锁定首次成功节点）",
    visible: (v) => v.mode === "fixed",
  },
  {
    key: "sources",
    label: "节点来源 URL（逗号分隔）",
    type: "csv",
    wide: true,
    required: true,
  },
  { key: "residential_only", label: "筛选住宅候选", type: "bool" },
  { key: "exclude_hosting", label: "排除托管机房", type: "bool" },
  {
    key: "geo_url",
    label: "IP 归属查询 URL",
    type: "url",
    wide: true,
    help: "必须包含一个 %s，占位出口 IP。",
  },
  {
    key: "probe_url",
    label: "出口验证 URL",
    type: "url",
    wide: true,
    help: "需要返回公网 IPv4 的 HTTPS 服务。",
  },
  { key: "dns", label: "隧道 DNS（IPv4:端口）" },
  { key: "require_isp", label: "必须识别为 ISP", type: "bool" },
  {
    key: "connect_timeout",
    label: "连接超时（秒）",
    type: "number",
    ...limits.connect_timeout,
  },
  {
    key: "health_interval",
    label: "健康检查间隔（秒）",
    type: "number",
    ...limits.health_interval,
  },
  {
    key: "max_connections",
    label: "最大连接数",
    type: "number",
    ...limits.max_connections,
    help: "客户端连接与转发流分别受此上限约束；UDP 控制连接不额外占用转发额度。",
  },
];
