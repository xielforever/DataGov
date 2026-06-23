// 系统管理 → 数据面集成
//
// 让 DataGov 控制面可视化并管理 Drift 数据面的多活多节点集成：
//   - 整体聚合（all_up / some_down / all_down / 未配置 / 不可达）+ KPI
//   - 统一实例列表（合并探活与管理视图）：关键字搜索 + 标签聚合筛选（工具栏）+ 分页 + 增删改
//   - 已注册连接数（project=governed，逐实例求和）
//   - 异常时的轻量提示（取代占地大的状态说明区）
//
// Drift 部署为共享 Postgres 的多活节点（CONTRACT §5：连接/任务状态全局一致），
// 故控制面操作打到任一健康节点结果一致。

import { useCallback, useEffect, useMemo, useState } from "react";
import toast from "react-hot-toast";
import { AlertTriangle, CheckCircle2, Info, Pencil, Plus, Plug, RefreshCw, Search, ServerCog, Trash2, XCircle } from "lucide-react";
import Breadcrumb from "../../components/common/Breadcrumb";
import ErrorFallback from "../../components/common/ErrorFallback";
import { CardSkeleton } from "../../components/common/Skeleton";
import {
  createDriftInstance,
  deleteDriftInstance,
  fetchDriftInstances,
  fetchDriftStatus,
  fetchTagDictionary,
  provisionDriftInstance,
  updateDriftInstance,
} from "../../services/api";
import type { DriftInstanceInfo, DriftIntegrationStatus, TagKeyWithValues } from "../../types/api";

// 整体聚合状态 → 展示元数据（徽章颜色 + 标签）
const OVERALL_META: Record<string, { label: string; color: string; bg: string; border: string }> = {
  all_up: { label: "全部在线", color: "text-emerald-300", bg: "bg-emerald-500/10", border: "border-emerald-500/30" },
  some_down: { label: "部分降级", color: "text-amber-300", bg: "bg-amber-500/10", border: "border-amber-500/30" },
  all_down: { label: "全部宕机", color: "text-red-300", bg: "bg-red-500/10", border: "border-red-500/30" },
  no_instances: { label: "无实例", color: "text-slate-300", bg: "bg-slate-500/10", border: "border-slate-500/30" },
  not_configured: { label: "未配置", color: "text-slate-300", bg: "bg-slate-500/10", border: "border-slate-500/30" },
};

// 单节点状态 → 徽章元数据（Drift /health 实测返回小写 ok，兼容 ok/UP/healthy）
const NODE_STATUS_META: Record<string, { label: string; color: string; bg: string; border: string }> = {
  ok: { label: "在线", color: "text-emerald-300", bg: "bg-emerald-500/10", border: "border-emerald-500/30" },
  UP: { label: "在线", color: "text-emerald-300", bg: "bg-emerald-500/10", border: "border-emerald-500/30" },
  healthy: { label: "在线", color: "text-emerald-300", bg: "bg-emerald-500/10", border: "border-emerald-500/30" },
  DEGRADED: { label: "降级", color: "text-amber-300", bg: "bg-amber-500/10", border: "border-amber-500/30" },
  DOWN: { label: "宕机", color: "text-red-300", bg: "bg-red-500/10", border: "border-red-500/30" },
  unreachable: { label: "不可达", color: "text-red-300", bg: "bg-red-500/10", border: "border-red-500/30" },
};

const formatCheckedAt = (iso: string): string => {
  if (!iso) return "—";
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString("zh-CN", { hour12: false });
};

export default function DriftIntegration() {
  const [status, setStatus] = useState<DriftIntegrationStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false);

  // Drift 实例管理（CRUD）—— 独立于探活状态，避免探活失败阻塞实例增删改。
  const [instances, setInstances] = useState<DriftInstanceInfo[]>([]);
  const [instancesLoading, setInstancesLoading] = useState(false);
  const [isInstanceModalOpen, setIsInstanceModalOpen] = useState(false);
  const [instanceModalMode, setInstanceModalMode] = useState<"create" | "edit">("create");
  // provisionMode 仅对 create 有效（edit 只能手动改 token，实例已存在 token）。
  const [provisionMode, setProvisionMode] = useState<"auto" | "manual">("auto");
  const [instanceForm, setInstanceForm] = useState<Partial<DriftInstanceInfo> & { token?: string; handshakeSecret?: string }>({});
  const [instanceSaving, setInstanceSaving] = useState(false);
  const [isDeleteConfirmOpen, setIsDeleteConfirmOpen] = useState(false);
  const [instanceToDelete, setInstanceToDelete] = useState<DriftInstanceInfo | null>(null);

  // 列表交互：关键字搜索 + 标签筛选 + 分页（实例过多时不全量堆叠）。
  const [keyword, setKeyword] = useState("");
  const [tagFilter, setTagFilter] = useState<string | null>(null); // 形如 "env=prd"
  const [currentPage, setCurrentPage] = useState(1);
  const pageSize = 10;

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(false);
    try {
      const data = (await fetchDriftStatus()) as DriftIntegrationStatus;
      setStatus(data);
    } catch {
      setError(true);
    } finally {
      setLoading(false);
    }
  }, []);

  // 加载实例列表（CRUD 表格用）。独立于探活状态加载，探活失败不影响实例管理。
  const loadInstances = useCallback(async () => {
    setInstancesLoading(true);
    try {
      const data = (await fetchDriftInstances()) as DriftInstanceInfo[];
      setInstances(data);
    } catch {
      toast.error("Drift 实例列表加载失败");
    } finally {
      setInstancesLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadData();
    void loadInstances();
  }, [loadData, loadInstances]);

  // 打开新建弹窗。
  const openCreateInstance = () => {
    setInstanceModalMode("create");
    setProvisionMode("auto"); // 默认推荐自动握手模式
    setInstanceForm({ tags: { env: "dev" } });
    setIsInstanceModalOpen(true);
  };

  // 打开编辑弹窗（预填实例字段）。
  const openEditInstance = (inst: DriftInstanceInfo) => {
    setInstanceModalMode("edit");
    setProvisionMode("manual"); // edit 不提供 provision（实例已有 token，只支持手动改）
    setInstanceForm({ ...inst, token: "" }); // token 留空：编辑时不改（除非显式填写）
    setIsInstanceModalOpen(true);
  };

  // 提交新建/编辑。校验必填 → 调 API → toast → 关闭 + 重新加载实例 + 刷新探活。
  const submitInstance = async () => {
    const { id, name, endpoint, token, tags, description, handshakeSecret } = instanceForm;
    const isAutoProvision = instanceModalMode === "create" && provisionMode === "auto";

    // 必填校验：ID 由后端自动生成，前端不收集。
    if (!name?.trim() || !endpoint?.trim()) {
      toast.error("请填写实例名称与 Endpoint");
      return;
    }
    // 名称不能与 endpoint 相同（前端先拦，后端亦校验）。
    if (name.trim() === endpoint.trim()) {
      toast.error("实例名称不能与 Endpoint 相同");
      return;
    }
    if (isAutoProvision && !handshakeSecret?.trim()) {
      toast.error("请填写握手密钥（handshake_secret）");
      return;
    }

    setInstanceSaving(true);
    try {
      if (isAutoProvision) {
        // 自动握手模式：后端调 Drift 握手端点拿 token 并入库，前端全程不见 token 明文。
        // datagov_id 由后端从全局配置 DATAGOV_ID 注入；id 由后端自动生成。两者均不在请求体里。
        await provisionDriftInstance({
          name: name as string,
          endpoint: endpoint as string,
          tags,
          handshake_secret: handshakeSecret as string,
          description,
        });
        toast.success("Drift 实例已自动纳管，token 已安全入库（不展示明文）");
      } else {
        const payload = { name, endpoint, token, tags, description };
        if (instanceModalMode === "create") {
          // id 由后端自动生成（drift_<rand>），不传。
          await createDriftInstance(payload);
          toast.success("Drift 实例已创建");
        } else if (id) {
          // edit：id 来自路径参数（实例原有 id）。
          await updateDriftInstance(id, payload);
          toast.success("Drift 实例已更新");
        }
      }
      setIsInstanceModalOpen(false);
      setInstanceForm({});
      await Promise.all([loadInstances(), loadData()]);
    } catch (err) {
      // 后端已返回可操作中文提示（含下一步：加CIDR/改secret/启用联邦/配置DATAGOV_ID等），直接 toast，延长展示时长。
      toast.error(err instanceof Error ? err.message : "Drift 实例保存失败", { duration: 6000 });
    } finally {
      setInstanceSaving(false);
    }
  };

  // 确认删除（软删）。
  const confirmDeleteInstance = async () => {
    if (!instanceToDelete) return;
    try {
      await deleteDriftInstance(instanceToDelete.id);
      toast.success("Drift 实例已删除");
      setIsDeleteConfirmOpen(false);
      setInstanceToDelete(null);
      await Promise.all([loadInstances(), loadData()]);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Drift 实例删除失败");
    }
  };

  // 探活结果按 instanceId 索引，供管理表合并探活状态/版本/错误。
  // 后端在 no_instances 分支返回 instances:null（非数组），这里做空数组兜底避免 forEach 报错。
  const healthById = useMemo(() => {
    const m = new Map<string, { reachable: boolean; status: string; version: string; error: string }>();
    (status?.instances ?? []).forEach((n) => {
      m.set(n.instanceId, { reachable: n.reachable, status: n.status, version: n.version, error: n.error });
    });
    return m;
  }, [status]);

  // 全平台标签聚合：{ "env=prd": 3, "region=cn": 5 }，供标签概览与筛选。
  const tagAggregation = useMemo(() => {
    const m = new Map<string, number>();
    instances.forEach((inst) => {
      Object.entries(inst.tags ?? {}).forEach(([k, v]) => {
        const key = v ? `${k}=${v}` : k;
        m.set(key, (m.get(key) ?? 0) + 1);
      });
    });
    return Array.from(m.entries()).sort((a, b) => b[1] - a[1]);
  }, [instances]);

  // 关键字 + 标签筛选后的实例列表。
  const filteredInstances = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    return instances.filter((inst) => {
      if (tagFilter) {
        const [tk, tv] = tagFilter.split("=");
        const v = inst.tags?.[tk];
        if (tv === undefined ? !v : v !== tv) return false;
      }
      if (kw) {
        const hay = `${inst.id} ${inst.name} ${inst.endpoint} ${inst.description}`.toLowerCase();
        if (!hay.includes(kw)) return false;
      }
      return true;
    });
  }, [instances, keyword, tagFilter]);

  // 分页切片。
  const totalPages = Math.max(1, Math.ceil(filteredInstances.length / pageSize));
  const safePage = Math.min(currentPage, totalPages);
  const pagedInstances = filteredInstances.slice((safePage - 1) * pageSize, safePage * pageSize);

  if (error) {
    return <ErrorFallback onRetry={() => void loadData()} />;
  }
  if (loading || !status) {
    return (
      <div className="space-y-6">
        <CardSkeleton />
      </div>
    );
  }

  const meta = OVERALL_META[status.overallStatus] ?? OVERALL_META.not_configured;
  const healthy = status.overallStatus === "all_up";
  // 后端 no_instances 分支返回 instances:null，这里做空数组兜底避免 .filter/.length 报错白屏。
  const statusInstances = status.instances ?? [];
  const reachableCount = statusInstances.filter((n) => n.reachable).length;

  return (
    <div className="space-y-6">
      {/* 标题区 */}
      <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
        <div>
          <Breadcrumb items={[{ label: "系统管理" }, { label: "数据面集成" }]} />
          <h1 className="flex flex-wrap items-center gap-3 text-2xl font-semibold text-white">
            数据面集成
            <span className={`rounded-md border ${meta.border} ${meta.bg} px-2 py-0.5 text-xs ${meta.color}`}>
              {meta.label}
            </span>
          </h1>
          <p className="mt-1 max-w-3xl text-sm text-slate-400">
            查看 Drift 数据面（多活多节点）的连通性与已注册连接。代理测试、元数据同步等数据面操作默认经 Drift 执行。
          </p>
        </div>
        <button
          onClick={() => void loadData()}
          className="inline-flex items-center gap-2 rounded-lg border border-slate-700 bg-slate-900 px-4 py-2 text-sm text-slate-300 hover:bg-slate-800"
        >
          <RefreshCw className="h-4 w-4" />
          刷新
        </button>
      </div>

      {/* KPI 卡片 */}
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <KpiCard
          label="整体状态"
          value={meta.label}
          desc={status.configured ? "Drift 数据面聚合" : "未启用 Drift"}
          icon={healthy ? CheckCircle2 : status.reachable ? AlertTriangle : XCircle}
          tone={healthy ? "text-emerald-300" : status.reachable ? "text-amber-300" : "text-slate-300"}
        />
        <KpiCard label="健康实例" value={`${reachableCount} / ${statusInstances.length}`} desc="可达 / 总实例数" icon={Plug} tone="text-cyan-300" />
        <KpiCard label="已注册连接" value={status.registeredCount} desc="project=governed" icon={ServerCog} tone="text-blue-300" />
        <KpiCard label="最近检查" value={formatCheckedAt(status.checkedAt)} desc="控制面探活时间" icon={RefreshCw} tone="text-purple-300" />
      </div>

      {/* 状态异常时的轻量提示（取代原占地大的状态说明区）。正常时不显示。 */}
      {!healthy && (
        <div className="flex items-start gap-2 rounded-lg border border-amber-500/20 bg-amber-500/5 px-4 py-2 text-xs text-amber-200/90">
          <Info className="mt-0.5 h-3.5 w-3.5 flex-shrink-0 text-amber-300" />
          <div>
            {status.message || "Drift 数据面存在异常。"}
            <span className="ml-1 text-amber-200/60">
              排查：确认节点监听地址与 <code className="text-amber-200">DATAGOV_DRIFT_ADDRESSES</code> 配置；多活下部分宕机会自动路由到健康节点。
            </span>
          </div>
        </div>
      )}

      {/* 统一实例列表：合并探活与管理视图，搜索 + 标签筛选 + 分页 + 增删改 */}
      <section className="rounded-lg border border-slate-800 bg-slate-900/60">
        <header className="border-b border-slate-800">
          {/* 第一行：标题（左）+ 搜索/新增（右），justify-between 两元素布局稳定 */}
          <div className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <h2 className="text-sm font-semibold text-white">实例管理</h2>
              <p className="mt-1 text-xs text-slate-500">维护 Drift 数据面实例（增删改 + 探活状态），删除为软删。共 {instances.length} 个，当前显示 {filteredInstances.length} 个。</p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <div className="relative">
                <Search className="absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-500" />
                <input
                  type="text"
                  value={keyword}
                  onChange={(e) => { setKeyword(e.target.value); setCurrentPage(1); }}
                  placeholder="搜索 ID / 名称 / Endpoint"
                  className="w-56 rounded-lg border border-slate-700 bg-slate-950 py-1.5 pl-8 pr-3 text-sm text-white placeholder-slate-500 focus:border-cyan-500 focus:outline-none"
                />
              </div>
              <button
                onClick={openCreateInstance}
                className="inline-flex items-center gap-1.5 rounded-lg bg-cyan-500/15 border border-cyan-500/30 px-3 py-1.5 text-xs text-cyan-300 hover:bg-cyan-500/25 transition"
              >
                <Plus className="h-3.5 w-3.5" />
                新增实例
              </button>
            </div>
          </div>

          {/* 第二行：标签筛选条（仅在有标签或已筛选时显示）。独立行，左对齐，不参与第一行的 justify-between。 */}
          {(tagAggregation.length > 0 || tagFilter) && (
            <div className="flex flex-wrap items-center gap-1.5 border-t border-slate-800/60 px-4 py-2.5">
              <span className="text-[11px] font-medium text-slate-400">标签筛选</span>
              {tagAggregation.map(([tag, count]) => {
                const active = tagFilter === tag;
                return (
                  <button
                    key={tag}
                    onClick={() => { setTagFilter(active ? null : tag); setCurrentPage(1); }}
                    className={`inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-xs transition ${
                      active
                        ? "border-cyan-500/40 bg-cyan-500/15 text-cyan-300"
                        : "border-slate-700 bg-slate-800/60 text-slate-400 hover:border-slate-600 hover:text-slate-200"
                    }`}
                  >
                    {tag}
                    <span className="rounded bg-slate-900/80 px-1 text-[10px] text-slate-500">{count}</span>
                  </button>
                );
              })}
              {tagFilter && (
                <button
                  onClick={() => { setTagFilter(null); setCurrentPage(1); }}
                  className="ml-1 inline-flex items-center gap-1 rounded-md border border-slate-700 bg-slate-800/40 px-2 py-0.5 text-xs text-slate-400 hover:text-slate-200"
                >
                  清除筛选 <span className="text-slate-500">{tagFilter}</span> ✕
                </button>
              )}
            </div>
          )}
        </header>

        {instancesLoading ? (
          <div className="p-6 text-center text-sm text-slate-500">加载实例列表...</div>
        ) : instances.length === 0 ? (
          <div className="p-6 text-center text-sm text-slate-500">暂无已注册的 Drift 实例，点击「新增实例」注册。</div>
        ) : filteredInstances.length === 0 ? (
          <div className="p-6 text-center text-sm text-slate-500">没有匹配筛选条件的实例。</div>
        ) : (
          <>
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="border-b border-slate-800 text-left text-xs text-slate-500">
                    <th className="px-4 py-2 font-medium">实例</th>
                    <th className="px-4 py-2 font-medium">Endpoint</th>
                    <th className="px-4 py-2 font-medium">标签</th>
                    <th className="px-4 py-2 font-medium">探活</th>
                    <th className="px-4 py-2 font-medium">版本</th>
                    <th className="px-4 py-2 font-medium text-right">操作</th>
                  </tr>
                </thead>
                <tbody>
                  {pagedInstances.map((inst) => {
                    // 合并探活结果（按 instanceId 关联）。
                    const h = healthById.get(inst.id);
                    const probeStatus = h?.status ?? (h ? "unreachable" : "unknown");
                    const nm = NODE_STATUS_META[probeStatus] ?? NODE_STATUS_META.unreachable;
                    return (
                      <tr key={inst.id} className="group border-b border-slate-800/60 last:border-0 hover:bg-slate-800/30 transition">
                        <td className="px-4 py-3">
                          <div className="font-mono text-slate-200">{inst.id}</div>
                          <div className="text-xs text-slate-400">{inst.name}</div>
                          {inst.description && <div className="mt-0.5 max-w-[200px] truncate text-[11px] text-slate-500" title={inst.description}>{inst.description}</div>}
                        </td>
                        <td className="px-4 py-3 font-mono text-xs text-slate-400 break-all">{inst.endpoint}</td>
                        <td className="px-4 py-3">
                          <div className="flex flex-wrap gap-1">
                            {inst.tags && Object.entries(inst.tags).map(([k, v]) => {
                              const tag = v ? `${k}=${v}` : k;
                              const active = tagFilter === tag;
                              return (
                                <button
                                  key={k}
                                  onClick={() => { setTagFilter(active ? null : tag); setCurrentPage(1); }}
                                  className={`rounded border px-1.5 py-0.5 text-[10px] transition ${
                                    active
                                      ? "border-cyan-500/40 bg-cyan-500/15 text-cyan-300"
                                      : "border-slate-700 bg-slate-800/60 text-slate-400 hover:text-slate-200"
                                  }`}
                                  title="按此标签筛选"
                                >
                                  {tag}
                                </button>
                              );
                            })}
                            {(!inst.tags || Object.keys(inst.tags).length === 0) && <span className="text-[11px] text-slate-600">—</span>}
                          </div>
                        </td>
                        <td className="px-4 py-3">
                          <span className={`rounded-md border ${nm.border} ${nm.bg} px-2 py-0.5 text-xs ${nm.color}`}>{nm.label}</span>
                          {h?.error && <div className="mt-1 max-w-[160px] truncate text-[10px] text-slate-500" title={h.error}>{h.error}</div>}
                        </td>
                        <td className="px-4 py-3 text-slate-400">{h?.version || "—"}</td>
                        <td className="px-4 py-3 text-right">
                          <div className="flex justify-end gap-2 opacity-0 group-hover:opacity-100 transition">
                            <button
                              onClick={() => openEditInstance(inst)}
                              className="inline-flex items-center gap-1 text-xs text-cyan-400 hover:text-cyan-300"
                              title="编辑"
                            >
                              <Pencil className="h-3.5 w-3.5" />
                              编辑
                            </button>
                            <button
                              onClick={() => { setInstanceToDelete(inst); setIsDeleteConfirmOpen(true); }}
                              className="inline-flex items-center gap-1 text-xs text-red-400 hover:text-red-300"
                              title="删除"
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                              删除
                            </button>
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>

            {/* 分页 */}
            {totalPages > 1 && (
              <div className="flex items-center justify-between border-t border-slate-800 px-4 py-2 text-xs text-slate-500">
                <span>第 {(safePage - 1) * pageSize + 1}-{Math.min(safePage * pageSize, filteredInstances.length)} 条，共 {filteredInstances.length} 条</span>
                <div className="flex items-center gap-1">
                  <button
                    onClick={() => setCurrentPage((p) => Math.max(1, p - 1))}
                    disabled={safePage === 1}
                    className="rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1 text-slate-300 hover:bg-slate-800 disabled:opacity-40 disabled:cursor-not-allowed"
                  >
                    上一页
                  </button>
                  <span className="px-2 text-slate-400">{safePage} / {totalPages}</span>
                  <button
                    onClick={() => setCurrentPage((p) => Math.min(totalPages, p + 1))}
                    disabled={safePage === totalPages}
                    className="rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1 text-slate-300 hover:bg-slate-800 disabled:opacity-40 disabled:cursor-not-allowed"
                  >
                    下一页
                  </button>
                </div>
              </div>
            )}
          </>
        )}
      </section>

      {/* 新建/编辑实例弹窗 */}
      {isInstanceModalOpen && (
        <InstanceFormModal
          mode={instanceModalMode}
          provisionMode={provisionMode}
          form={instanceForm}
          saving={instanceSaving}
          onChange={setInstanceForm}
          onProvisionModeChange={setProvisionMode}
          onCancel={() => { setIsInstanceModalOpen(false); setInstanceForm({}); }}
          onSubmit={submitInstance}
        />
      )}

      {/* 删除确认弹窗 */}
      {isDeleteConfirmOpen && instanceToDelete && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm">
          <div className="w-96 rounded-2xl border border-slate-800 bg-slate-950 shadow-2xl p-6 text-center">
            <div className="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-full bg-red-500/20 text-red-400">
              <Trash2 className="h-6 w-6" />
            </div>
            <h3 className="mb-2 text-lg font-semibold text-white">确认删除该 Drift 实例？</h3>
            <p className="mb-6 text-sm text-slate-400">
              将软删除实例 <strong className="text-slate-200">{instanceToDelete.name}（{instanceToDelete.id}）</strong>，删除后该 endpoint 可重新注册。
            </p>
            <div className="flex justify-center gap-3">
              <button onClick={() => { setIsDeleteConfirmOpen(false); setInstanceToDelete(null); }} className="rounded-lg border border-slate-700 bg-slate-800/50 px-4 py-2 text-sm text-slate-300 hover:bg-slate-800">
                取消
              </button>
              <button onClick={confirmDeleteInstance} className="rounded-lg bg-red-500 px-4 py-2 text-sm font-medium text-white hover:bg-red-600">
                确认删除
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

// ---- 局部子组件 ----

function KpiCard({
  label, value, desc, icon: Icon, tone,
}: {
  label: string;
  value: string | number;
  desc: string;
  icon: React.ComponentType<{ className?: string }>;
  tone: string;
}) {
  return (
    <div className="rounded-lg border border-slate-800 bg-slate-900/60 p-4">
      <div className="flex items-center justify-between">
        <span className="text-xs text-slate-400">{label}</span>
        <Icon className={`h-4 w-4 ${tone}`} />
      </div>
      <div className="mt-2 truncate text-xl font-semibold text-white" title={String(value)}>{value}</div>
      <div className="mt-1 truncate text-xs text-slate-500">{desc}</div>
    </div>
  );
}

// 标签输入器：两级下拉（键 → 值）+ 已选 chips + 词表外 key=value 输入兜底。
// 替代早期「平铺 chip 网格」实现——后者把所有词表键值铺开占弹窗近一半空间，下拉形式更紧凑。
// - 键下拉：选项 = dictionary 的键；值下拉：动态显示选中键的可选值。
// - 兜底输入框：词表外的自定义标签可输入 key=value 回车添加（drift_instances.tags 是开放 jsonb）。
function TagInput({
  tags, onChange, dictionary,
}: {
  tags: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  dictionary: TagKeyWithValues[];
}) {
  const [selectedKey, setSelectedKey] = useState("");
  const [draft, setDraft] = useState("");

  // 选中键对应的词表条目（用于渲染值下拉选项）。
  const selectedKW = dictionary.find((d) => d.id === selectedKey) ?? null;

  const addSelected = () => {
    if (!selectedKey) return;
    // 值下拉未选时 value 为空字符串，允许只设键（如 cloud=）。
    const select = document.getElementById("tag-value-select") as HTMLSelectElement | null;
    const value = select?.value ?? "";
    if (tags[selectedKey] === value && value !== "") {
      // 已存在相同键值，清空选择即可。
      setSelectedKey("");
      return;
    }
    onChange({ ...tags, [selectedKey]: value });
    setSelectedKey(""); // 添加后清空键选择，值下拉随之禁用。
  };

  const removeKey = (key: string) => {
    const next = { ...tags };
    delete next[key];
    onChange(next);
  };

  const addEntry = (raw: string) => {
    const text = raw.trim();
    if (!text) return;
    const idx = text.indexOf("=");
    const key = (idx === -1 ? text : text.slice(0, idx)).trim();
    const val = (idx === -1 ? "" : text.slice(idx + 1)).trim();
    if (!key) return;
    if (tags[key] === val && val !== "") return;
    onChange({ ...tags, [key]: val });
  };

  const entries = Object.entries(tags);

  // 判断已选标签是否在词表内（与旧实现一致：词表外用 amber 警示）。
  const isInDictionary = (key: string, value: string): boolean => {
    const kw = dictionary.find((d) => d.id === key);
    if (!kw) return false;
    if (!value) return true;
    return kw.values.some((v) => v.value === value);
  };

  const selectCls = "rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white focus:border-cyan-500 focus:outline-none disabled:opacity-50 disabled:cursor-not-allowed";

  return (
    <div className="space-y-2">
      {/* 已选标签 chips：词表内 cyan，词表外 amber 警示 */}
      {entries.length > 0 && (
        <div className="flex flex-wrap gap-1.5">
          {entries.map(([k, v]) => {
            const inDict = isInDictionary(k, v);
            return (
              <span
                key={k}
                title={inDict ? "词表内标签" : `非词表标签：建议在「标签词表」页维护 ${k} 及其可选值`}
                className={`inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-xs ${
                  inDict
                    ? "border-cyan-500/30 bg-cyan-500/10 text-cyan-300"
                    : "border-amber-500/40 bg-amber-500/10 text-amber-300"
                }`}
              >
                {!inDict && <span title="非词表">⚠</span>}
                {v ? `${k}=${v}` : k}
                <button type="button" onClick={() => removeKey(k)} className={`hover:opacity-80 ${inDict ? "text-cyan-400/60 hover:text-cyan-200" : "text-amber-400/60 hover:text-amber-200"}`} title="移除">✕</button>
              </span>
            );
          })}
        </div>
      )}

      {/* 两级下拉：键 → 值 → 添加 */}
      <div className="flex flex-wrap items-center gap-2">
        <select
          value={selectedKey}
          onChange={(e) => setSelectedKey(e.target.value)}
          className={selectCls}
          title="选择标签键"
        >
          <option value="">选择键…</option>
          {dictionary.map((kw) => (
            <option key={kw.id} value={kw.id}>{kw.name}（{kw.id}）</option>
          ))}
        </select>
        <select
          id="tag-value-select"
          disabled={!selectedKW || selectedKW.values.length === 0}
          defaultValue=""
          key={selectedKey /* 切换键时重置值下拉 */}
          className={selectCls}
          title={selectedKW ? "选择标签值" : "请先选择键"}
        >
          <option value="">{selectedKW && selectedKW.values.length > 0 ? "选择值…" : "（无可选值，留空只设键）"}</option>
          {selectedKW?.values.map((v) => (
            <option key={v.id} value={v.value}>{v.label || v.value}</option>
          ))}
        </select>
        <button
          type="button"
          onClick={addSelected}
          disabled={!selectedKey}
          className="rounded-lg border border-cyan-500/30 bg-cyan-500/15 px-3 py-2 text-xs text-cyan-300 hover:bg-cyan-500/25 transition disabled:opacity-40 disabled:cursor-not-allowed"
          title="添加该标签"
        >
          添加
        </button>
      </div>

      {/* 兜底输入框：词表外的自定义标签可输入 key=value 回车添加 */}
      <input
        type="text"
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            addEntry(draft);
            setDraft("");
          }
        }}
        placeholder="或输入 key=value 回车添加（词表外自定义标签会标记 ⚠）"
        className="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white placeholder-slate-500 focus:border-cyan-500 focus:outline-none"
      />
    </div>
  );
}

// 实例新建/编辑弹窗。编辑时 ID 只读；token 留空表示不改。
// 新建时弹窗顶部提供「自动握手 / 手动 Token」模式切换：
//   - 自动握手（默认推荐）：隐藏 Token，改填握手密钥 + DataGov ID；提交走 provision（后端调 Drift 握手拿 token，前端不见明文）。
//   - 手动 Token：保留原有 Token 字段与 create/update 路径（兜底）。
// 编辑模式不支持 provision（实例已有 token，仅可手动改），故隐藏模式切换。
// 标签用 TagInput 组件：从词表动态加载可选键值 + 输入 key=value 回车兜底 + chip 删除。
function InstanceFormModal({
  mode, provisionMode, form, saving, onChange, onProvisionModeChange, onCancel, onSubmit,
}: {
  mode: "create" | "edit";
  provisionMode: "auto" | "manual";
  form: Partial<DriftInstanceInfo> & { token?: string; handshakeSecret?: string };
  saving: boolean;
  onChange: (next: Partial<DriftInstanceInfo> & { token?: string; handshakeSecret?: string }) => void;
  onProvisionModeChange: (next: "auto" | "manual") => void;
  onCancel: () => void;
  onSubmit: () => void;
}) {
  const tags = form.tags ?? {};
  const setTags = (next: Record<string, string>) => onChange({ ...form, tags: next });

  // 打开弹窗时加载标签词表，供 TagInput 渲染候选键值。加载失败则词表为空（降级为纯输入）。
  const [tagDictionary, setTagDictionary] = useState<TagKeyWithValues[]>([]);
  useEffect(() => {
    let mounted = true;
    fetchTagDictionary()
      .then((data) => { if (mounted) setTagDictionary(data as TagKeyWithValues[]); })
      .catch(() => { /* 静默：降级为纯输入 */ });
    return () => { mounted = false; };
  }, []);

  const inputCls = "w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white placeholder-slate-500 focus:border-cyan-500 focus:outline-none";
  // 自动握手模式仅在 create 时可选；edit 始终手动。
  const showModeSwitch = mode === "create";
  const isAutoProvision = showModeSwitch && provisionMode === "auto";

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm">
      <div className="w-[520px] rounded-2xl border border-slate-800 bg-slate-950 shadow-2xl">
        <div className="flex items-center justify-between border-b border-slate-800 px-6 py-4">
          <h3 className="text-lg font-semibold text-white">{mode === "create" ? "新增 Drift 实例" : "编辑 Drift 实例"}</h3>
          <button onClick={onCancel} className="rounded p-1 text-slate-400 hover:bg-slate-800 hover:text-white">✕</button>
        </div>
        <div className="space-y-4 p-6">
          {/* 模式切换：仅 create 显示。自动握手（推荐）/ 手动 Token */}
          {showModeSwitch && (
            <div className="flex items-center gap-1 rounded-lg border border-slate-800 bg-slate-900/60 p-1">
              <button
                type="button"
                onClick={() => onProvisionModeChange("auto")}
                className={`flex-1 rounded-md px-3 py-1.5 text-xs font-medium transition ${
                  provisionMode === "auto"
                    ? "bg-cyan-500/20 text-cyan-300 border border-cyan-500/40"
                    : "text-slate-400 hover:text-slate-200 border border-transparent"
                }`}
              >
                🔗 自动握手（推荐）
              </button>
              <button
                type="button"
                onClick={() => onProvisionModeChange("manual")}
                className={`flex-1 rounded-md px-3 py-1.5 text-xs font-medium transition ${
                  provisionMode === "manual"
                    ? "bg-cyan-500/20 text-cyan-300 border border-cyan-500/40"
                    : "text-slate-400 hover:text-slate-200 border border-transparent"
                }`}
              >
                手动 Token
              </button>
            </div>
          )}

          {/* 自动握手模式说明：告知用户前置条件 + 全程不见 token 明文 */}
          {isAutoProvision && (
            <div className="flex items-start gap-2 rounded-lg border border-cyan-500/20 bg-cyan-500/5 px-3 py-2 text-[11px] text-cyan-200/90">
              <Info className="mt-0.5 h-3.5 w-3.5 flex-shrink-0 text-cyan-300" />
              <div>
                自动从 Drift 联邦握手端点获取 token 并入库，全程不展示明文。前置：Drift 侧已通过 <code className="text-cyan-200">POST /api/v1/federation/trusted-datagov</code> 配置本 DataGov（id + secret + 出口 IP 白名单）。
              </div>
            </div>
          )}

          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-400">实例名称 <span className="text-red-400">*</span></label>
            <input
              type="text"
              value={form.name ?? ""}
              onChange={(e) => onChange({ ...form, name: e.target.value })}
              className={inputCls}
              placeholder="如 dev-Drift / 国内云-Drift"
            />
            <p className="mt-1 text-[11px] text-slate-500">人读的展示名，不能与 Endpoint 相同。实例 ID 由系统自动生成。</p>
          </div>
          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-400">Endpoint <span className="text-red-400">*</span></label>
            <input
              type="text"
              value={form.endpoint ?? ""}
              onChange={(e) => onChange({ ...form, endpoint: e.target.value })}
              className={inputCls}
              placeholder="如 http://10.40.64.10:8090"
            />
          </div>
          {isAutoProvision ? (
            // 自动握手模式：握手密钥 + DataGov ID（替代 Token 字段，由后端自动拿 token）。
            <>
              <div>
                <label className="mb-1.5 block text-xs font-medium text-slate-400">握手密钥（handshake_secret） <span className="text-red-400">*</span></label>
                <input
                  type="password"
                  value={form.handshakeSecret ?? ""}
                  onChange={(e) => onChange({ ...form, handshakeSecret: e.target.value })}
                  className={inputCls}
                  placeholder="双方约定的联邦握手密钥"
                />
                <p className="mt-1 text-[11px] text-slate-500">需与 Drift 侧 trusted_datagov.handshake_secret 完全一致。</p>
              </div>
            </>
          ) : (
            // 手动模式：原有 Token 字段（edit 时留空表示不改）。
            <div>
              <label className="mb-1.5 block text-xs font-medium text-slate-400">访问 Token</label>
              <input
                type="password"
                value={form.token ?? ""}
                onChange={(e) => onChange({ ...form, token: e.target.value })}
                className={inputCls}
                placeholder={mode === "edit" ? "留空表示不修改" : "drift_<base64> Bearer token"}
              />
            </div>
          )}
          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-400">标签</label>
            <TagInput tags={tags} onChange={setTags} dictionary={tagDictionary} />
          </div>
          <div>
            <label className="mb-1.5 block text-xs font-medium text-slate-400">描述</label>
            <textarea
              value={form.description ?? ""}
              onChange={(e) => onChange({ ...form, description: e.target.value })}
              rows={2}
              className={inputCls}
              placeholder="选填，实例用途说明"
            />
          </div>
        </div>
        <div className="flex justify-end gap-3 border-t border-slate-800 px-6 py-4">
          <button onClick={onCancel} className="rounded-lg border border-slate-700 bg-slate-800/50 px-4 py-2 text-sm text-slate-300 hover:bg-slate-800">
            取消
          </button>
          <button
            onClick={onSubmit}
            disabled={saving}
            className="rounded-lg bg-gradient-to-r from-cyan-500 to-blue-500 px-4 py-2 text-sm font-medium text-white shadow-lg shadow-cyan-500/20 hover:shadow-cyan-500/40 disabled:opacity-50 disabled:cursor-not-allowed"
          >
            {saving ? "保存中..." : (isAutoProvision ? "🔗 自动纳管" : "保存")}
          </button>
        </div>
      </div>
    </div>
  );
}
