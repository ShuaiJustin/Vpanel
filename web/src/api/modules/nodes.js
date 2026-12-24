/**
 * 节点管理 API
 * 处理节点的增删改查、状态管理、Token 管理等操作
 * Requirements: 1.1-1.7
 */
import api from "../base";

export const nodesApi = {
  /**
   * 获取节点列表
   * @param {Object} params - 查询参数
   * @param {number} params.limit - 每页数量
   * @param {number} params.offset - 偏移量
   * @param {string} params.status - 状态过滤 (online, offline, unhealthy)
   * @param {string} params.region - 地区过滤
   * @param {number} params.group_id - 分组 ID 过滤
   * @returns {Promise<Object>} 节点列表和总数
   */
  list: (params) => api.get("/admin/nodes", { params }),

  /**
   * 获取单个节点
   * @param {number|string} id - 节点 ID
   * @returns {Promise<Object>} 节点信息
   */
  get: (id) => api.get(`/admin/nodes/${id}`),

  createAccessDomain: (id) =>
    api.post(`/admin/nodes/${id}/access-domain`, null, { silent: true }),

  /**
   * 获取节点流量采集诊断
   * @param {number|string} id - 节点 ID
   * @returns {Promise<Object>} 流量采集诊断
   */
  getTrafficDiagnostic: (id, refresh = false) => api.get(`/admin/nodes/${id}/traffic-diagnostic`, {
    params: refresh ? { refresh: 1 } : undefined,
    silent: true,
  }),

  /**
   * 创建节点
   * @param {Object} data - 节点数据
   * @param {string} data.name - 节点名称
   * @param {string} data.address - 节点地址 (IP 或域名)
   * @param {number} data.port - Agent 端口
   * @param {string[]} data.tags - 标签
   * @param {string} data.region - 地区
   * @param {number} data.weight - 负载均衡权重
   * @param {number} data.max_users - 最大用户数 (0 = 无限制)
   * @param {string[]} data.ip_whitelist - IP 白名单
   * @returns {Promise<Object>} 创建的节点 (包含 token)
   */
  create: (data) =>
    api.post("/admin/nodes", data, {
      timeout: 300000, // 5 分钟超时（用于自动部署）
    }),

  /**
   * 更新节点
   * @param {number|string} id - 节点 ID
   * @param {Object} data - 节点数据
   * @returns {Promise<Object>} 更新后的节点
   */
  update: (id, data) => api.put(`/admin/nodes/${id}`, data),

  saveSSHMetadata: (id, data) =>
    api.post(`/admin/nodes/${id}/ssh-metadata`, data, { silent: true }),

  /**
   * 删除节点
   * @param {number|string} id - 节点 ID
   * @returns {Promise<void>}
   */
  delete: (id) => api.delete(`/admin/nodes/${id}`),

  /**
   * 更新节点状态
   * @param {number|string} id - 节点 ID
   * @param {string} status - 状态 (online, offline, unhealthy)
   * @returns {Promise<void>}
   */
  updateStatus: (id, status) =>
    api.put(`/admin/nodes/${id}/status`, { status }),

  /**
   * 生成节点 Token
   * @param {number|string} id - 节点 ID
   * @returns {Promise<Object>} 包含新 token
   */
  generateToken: (id) => api.post(`/admin/nodes/${id}/token`, null, { silent: true }),

  /**
   * 轮换节点 Token
   * @param {number|string} id - 节点 ID
   * @returns {Promise<Object>} 包含新 token
   */
  rotateToken: (id) => api.post(`/admin/nodes/${id}/token/rotate`, null, { silent: true }),

  /**
   * 撤销节点 Token
   * @param {number|string} id - 节点 ID
   * @returns {Promise<void>}
   */
  revokeToken: (id) => api.post(`/admin/nodes/${id}/token/revoke`, null, { silent: true }),

  /**
   * 获取节点统计信息
   * @returns {Promise<Object>} 按状态分组的统计和总用户数
   */
  getStatistics: () => api.get("/admin/nodes/statistics"),

  /**
   * 根据地址和地区自动生成节点名称
   * @param {Object} params - 查询参数
   * @param {string} params.address - 节点地址（IP 或域名）
   * @param {string} [params.region] - 手动选择的地区
   * @returns {Promise<Object>} 名称建议结果
   */
  suggestName: (params) => api.get("/admin/nodes/name-suggestion", { params }),

  /**
   * 获取节点流量统计
   * @param {number|string} id - 节点 ID
   * @param {Object} params - 查询参数
   * @param {string} params.start - 开始时间 (RFC3339)
   * @param {string} params.end - 结束时间 (RFC3339)
   * @returns {Promise<Object>} 流量统计
   */
  getTraffic: (id, params) => api.get(`/admin/nodes/${id}/traffic`, { params }),

  /**
   * 获取节点流量 Top 用户
   * @param {number|string} id - 节点 ID
   * @param {Object} params - 查询参数
   * @param {number} params.limit - 返回数量
   * @param {string} params.start - 开始时间
   * @param {string} params.end - 结束时间
   * @returns {Promise<Object>} Top 用户列表
   */
  getTopUsers: (id, params) =>
    api.get(`/admin/nodes/${id}/traffic/top-users`, { params }),

  /**
   * 获取总流量统计
   * @param {Object} params - 查询参数
   * @param {string} params.start - 开始时间
   * @param {string} params.end - 结束时间
   * @returns {Promise<Object>} 总流量统计
   */
  getTotalTraffic: (params) =>
    api.get("/admin/nodes/traffic/total", { params }),

  /**
   * 获取按节点分组的流量统计
   * @param {Object} params - 查询参数
   * @returns {Promise<Object>} 按节点分组的流量
   */
  getTrafficByNode: (params) =>
    api.get("/admin/nodes/traffic/by-node", { params }),

  /**
   * 获取按分组的流量统计
   * @param {Object} params - 查询参数
   * @returns {Promise<Object>} 按分组的流量
   */
  getTrafficByGroup: (params) =>
    api.get("/admin/nodes/traffic/by-group", { params }),

  /**
   * 获取聚合流量统计
   * @param {Object} params - 查询参数
   * @returns {Promise<Object>} 聚合统计
   */
  getAggregatedStats: (params) =>
    api.get("/admin/nodes/traffic/aggregated", { params }),

  /**
   * 获取实时流量统计
   * @returns {Promise<Object>} 实时流量数据
   */
  getRealTimeStats: () => api.get("/admin/nodes/traffic/realtime"),

  /**
   * 获取集群健康状态
   * @returns {Promise<Object>} 集群健康概览
   */
  getClusterHealth: () => api.get("/admin/nodes/cluster-health"),

  /** Read-only network quality diagnostics and history. */
  getNetworkQualityLatest: (id) => api.get(`/admin/nodes/${id}/network-quality/latest`),
  getNetworkQualityHistory: (id, params) => api.get(`/admin/nodes/${id}/network-quality/history`, { params }),
  runNetworkQuality: (id, data = {}) => api.post(`/admin/nodes/${id}/network-quality/run`, data, { silent: true, timeout: 120000 }),

  /**
   * 远程部署 Agent
   * @param {number|string} id - 节点 ID
   * @param {Object} data - 部署配置
   * @param {string} data.host - 远程服务器 IP/域名
   * @param {number} data.port - SSH 端口 (默认 22)
   * @param {string} data.username - SSH 用户名
   * @param {string} data.password - SSH 密码 (可选)
   * @param {string} data.private_key - SSH 私钥 (可选)
   * @returns {Promise<Object>} 部署结果
   */
  deployAgent: (id, data) =>
    api.post(`/admin/nodes/${id}/deploy`, data, { silent: true }),

  /**
   * 获取节点自动安装状态
   * @param {number|string} id - 节点 ID
   * @returns {Promise<Object>} 安装状态、步骤和日志
   */
  getInstallStatus: (id) => api.get(`/admin/nodes/${id}/install-status`),

  /**
   * 获取节点网络优化配置元数据
   * @param {number|string} id - 节点 ID
   * @returns {Promise<Object>}
   */
  getNetworkOptimizationProfile: (id) =>
    api.get(`/admin/nodes/${id}/network-optimization`),

  /**
   * 检测节点当前网络优化状态
   * @param {number|string} id - 节点 ID
   * @param {Object} data - SSH 输入
   * @returns {Promise<Object>}
   */
  inspectNetworkOptimization: (id, data) =>
    api.post(`/admin/nodes/${id}/network-optimization/inspect`, data, {
      silent: true,
      // Allow SSH dial (30s), command execution (30s), and response overhead.
      timeout: 90000,
    }),

  /**
   * 应用节点网络优化
   * @param {number|string} id - 节点 ID
   * @param {Object} data - SSH 和优化设置
   * @returns {Promise<Object>}
   */
  applyNetworkOptimization: (id, data) =>
    api.post(`/admin/nodes/${id}/network-optimization/apply`, data, {
      silent: true,
      timeout: 300000,
    }),

  /**
   * 回滚节点网络优化
   * @param {number|string} id - 节点 ID
   * @param {Object} data - SSH 输入
   * @returns {Promise<Object>}
   */
  rollbackNetworkOptimization: (id, data) =>
    api.post(`/admin/nodes/${id}/network-optimization/rollback`, data, {
      silent: true,
      timeout: 300000,
    }),

  /**
   * 获取节点最近一次 IP 质量体检报告与任务状态
   * @param {number|string} id - 节点 ID
   * @returns {Promise<Object>}
   */
  getIPQuality: (id) =>
    api.get(`/admin/nodes/${id}/ip-quality`, {
      silent: true,
    }),

  /**
   * 触发节点 IP 质量体检（基于 xykt/IPQuality 异步执行）
   * @param {number|string} id - 节点 ID
   * @param {Object} data - 检测模式（dual/ipv4/ipv6）与可选 SSH 配置
   * @returns {Promise<Object>}
   */
  runIPQuality: (id, data = {}) =>
    api.post(`/admin/nodes/${id}/ip-quality/run`, data, {
      silent: true,
    }),

  /**
   * 节点 IP 连接与流量监控（基于 ipmon）
   */
  getIPMonitorStatus: (id) =>
    api.get(`/admin/nodes/${id}/ip-monitor/status`, { silent: true, timeout: 30000 }),

  getIPMonitorLive: (id, params = {}) =>
    api.get(`/admin/nodes/${id}/ip-monitor/live`, { params, silent: true, timeout: 30000 }),

  getIPMonitorDay: (id, params = {}) =>
    api.get(`/admin/nodes/${id}/ip-monitor/day`, { params, silent: true, timeout: 30000 }),

  getIPMonitorMonth: (id, params = {}) =>
    api.get(`/admin/nodes/${id}/ip-monitor/month`, { params, silent: true, timeout: 30000 }),

  getIPMonitorIPHistory: (id, params = {}) =>
    api.get(`/admin/nodes/${id}/ip-monitor/ip`, { params, silent: true, timeout: 30000 }),

  getIPMonitorApps: (id, params = {}) =>
    api.get(`/admin/nodes/${id}/ip-monitor/apps`, { params, silent: true, timeout: 30000 }),

  installIPMonitor: (id) =>
    api.post(`/admin/nodes/${id}/ip-monitor/install`, {}, { silent: true, timeout: 200000 }),

  uninstallIPMonitor: (id) =>
    api.post(`/admin/nodes/${id}/ip-monitor/uninstall`, {}, { silent: true, timeout: 90000 }),

  /**
   * 启动节点内核
   * @param {number|string} id - 节点 ID
   * @returns {Promise<Object>} 队列结果
   */
  startCore: (id) => api.post(`/admin/nodes/${id}/core/start`),

  /**
   * 重启节点内核
   * @param {number|string} id - 节点 ID
   * @returns {Promise<Object>} 队列结果
   */
  restartCore: (id) => api.post(`/admin/nodes/${id}/core/restart`),

  /**
   * 同步节点配置
   * @param {number|string} id - 节点 ID
   * @returns {Promise<Object>} 队列结果
   */
  syncCoreConfig: (id) => api.post(`/admin/nodes/${id}/core/sync-config`),
  updateAgent: (id) => api.post(`/admin/nodes/${id}/agent/update`),

  /**
   * 切换/升级节点 Xray 内核版本
   * @param {number|string} id - 节点 ID
   * @param {string} version - 目标版本号（如 1.8.4），空字符串表示最新版
   * @returns {Promise<Object>} 队列结果
   */
  installCoreVersion: (id, version = '') => api.post(`/admin/nodes/${id}/core/install-version`, { version }),

  /**
   * 从 GitHub 获取可用的 Xray 版本列表（面板代理，带缓存）
   * @param {boolean} refresh - true 强制重新拉取，跳过缓存
   * @returns {Promise<{versions: Array, cached: boolean, cached_at: string}>}
   */
  listAvailableCoreVersions: (refresh = false) =>
    api.get('/admin/nodes/xray/available-versions', { params: refresh ? { refresh: 1 } : {}, silent: true }),

  /**
   * 获取部署脚本
   * @param {number|string} id - 节点 ID
   * @param {string} panelUrl - 面板 URL (可选)
   * @returns {Promise<Blob>} 脚本文件
   */
  getDeployScript: (id, panelUrl) => {
    const params = panelUrl ? { panel_url: panelUrl } : {};
    return api.get(`/admin/nodes/${id}/deploy/script`, {
      params,
      responseType: "blob",
    });
  },

  /**
   * 测试 SSH 连接
   * @param {Object} data - 连接配置
   * @param {string} data.host - 远程服务器 IP/域名
   * @param {number} data.port - SSH 端口 (默认 22)
   * @param {string} data.username - SSH 用户名
   * @param {string} data.password - SSH 密码 (可选)
   * @param {string} data.private_key - SSH 私钥 (可选)
   * @returns {Promise<Object>} 测试结果
   */
  testConnection: (data) => api.post("/admin/nodes/test-connection", data),
};

export default nodesApi;
