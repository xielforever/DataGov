// 新建数据源弹窗：类型选择 → 连接配置 两步流程。
//
// 工程化要点：
// - 类型化表单状态（CreateForm），端口 input 用 string 但提交转 number；
// - 字段元数据驱动（NEEDS_DATABASE / DATABASE_FIELD）：Kafka/Redis 隐藏库字段，ES/Mongo 差异化标签；
// - 字段级内联校验（fieldErrors），提交按钮在未通过校验时禁用；
// - 密码显隐切换、提交中防关闭（背景/ESC/取消锁定）；
// - 创建后据 driftRegistration 反馈 Drift 注册状态（CONTRACT.md §5）。
// 表单内不做连接测试——测试能力留在列表页走 Drift（职责单一）。

import { useEffect, useMemo, useState } from "react";
import { Eye, EyeOff } from "lucide-react";
import toast from "react-hot-toast";
import { createMetadataDataSource, fetchDriftInstances, fetchSupportedDbTypes, registerDriftBinding } from "../../services/api";
import type { CreateMetadataDataSourceResult, DriftInstanceInfo, SupportedDbTypeInfo } from "../../types/api";
import {
  DEFAULT_PORTS, ENV_OPTIONS, NEEDS_DATABASE, TYPE_ICONS,
  databaseFieldLabel, databaseFieldPlaceholder,
} from "./datasource-config";
import type { DataSourceType } from "./datasource-config";

type Step = "type" | "config";

interface CreateForm {
  name: string;
  host: string;
  port: string;
  database: string;
  username: string;
  password: string;
  env: string;
  owner: string;
  department: string;
  description: string;
  driftInstanceIds: string[];
}

const EMPTY_FORM: CreateForm = {
  name: "", host: "", port: "", database: "", username: "",
  password: "", env: "测试", owner: "", department: "", description: "",
  driftInstanceIds: [],
};

interface Props {
  open: boolean;
  onClose: () => void;
  onCreated: () => void; // 创建成功后回调（通常是刷新列表）
}

export default function CreateDataSourceModal({ open, onClose, onCreated }: Props) {
  const [step, setStep] = useState<Step>("type");
  const [selectedType, setSelectedType] = useState<DataSourceType | null>(null);
  const [form, setForm] = useState<CreateForm>(EMPTY_FORM);
  const [submitting, setSubmitting] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [driftInstances, setDriftInstances] = useState<DriftInstanceInfo[]>([]);
  const [instancesLoading, setInstancesLoading] = useState(false);
  // Drift 支持的数据源类型（从 API 动态读取，降级用静态 TYPE_ICONS）
  const [supportedTypes, setSupportedTypes] = useState<SupportedDbTypeInfo[]>([]);
  const [typesLoading, setTypesLoading] = useState(false);
  // 创建结果（缺口1：展示 Bindings 明细，含每个实例注册成功/失败原因）
  const [result, setResult] = useState<CreateMetadataDataSourceResult | null>(null);

  // 当前类型是否接入 Drift 数据面（根据 registrable 字段判断，而非仅判断存在于 supportedTypes）
  const driftSupported = selectedType != null && supportedTypes.some((t) => t.type === selectedType && t.registrable !== false);

  // 加载 Drift 支持的数据源类型（用于渲染第一步类型选择列表）
  const loadSupportedTypes = () => {
    setTypesLoading(true);
    fetchSupportedDbTypes()
      .then((items) => setSupportedTypes(items))
      .catch(() => setSupportedTypes([]))  // 降级：渲染时回退到 TYPE_ICONS
      .finally(() => setTypesLoading(false));
  };

  // 加载可选 Drift 实例（全部列出，不按 env 过滤——Drift 实例选择独立于数据源的 env/tags，
  // 是纯用户可选行为）。仅 Drift 支持的类型才加载。
  const loadDriftInstances = () => {
    setInstancesLoading(true);
    fetchDriftInstances()
      .then((items) => setDriftInstances(items))
      .catch(() => setDriftInstances([]))
      .finally(() => setInstancesLoading(false));
  };

  // 打开时重置到第一步，并加载支持类型列表
  useEffect(() => {
    if (open) {
      setStep("type");
      setSelectedType(null);
      setForm(EMPTY_FORM);
      setShowPassword(false);
      setResult(null);
      loadSupportedTypes();
    }
  }, [open]);

  const updateField = (field: keyof CreateForm, value: string | string[]) =>
    setForm((prev) => ({ ...prev, [field]: value }));

  const pickTypeAndAdvance = (type: DataSourceType) => {
    // 从 supportedTypes 取默认端口，降级用 DEFAULT_PORTS
    const supported = supportedTypes.find((t) => t.type === type);
    const defaultPort = supported?.defaultPort ?? DEFAULT_PORTS[type];
    setSelectedType(type);
    setForm((prev) => ({
      ...prev,
      port: String(defaultPort),
      name: prev.name || `${type.toLowerCase()}_source`,
    }));
    setStep("config");
    // 进入配置步时加载全部可选 Drift 实例（仅 Drift 实际可注册的类型才加载）
    if (supportedTypes.some((t) => t.type === type && t.registrable !== false)) {
      loadDriftInstances();
    }
  };

  // 切换某 Drift 实例的选中态（多选）
  const toggleInstance = (id: string) => {
    setForm((prev) => {
      const has = prev.driftInstanceIds.includes(id);
      return {
        ...prev,
        driftInstanceIds: has
          ? prev.driftInstanceIds.filter((x) => x !== id)
          : [...prev.driftInstanceIds, id],
      };
    });
  };

  // 字段级校验：返回错误信息映射（仅校验当前步可见字段）
  const fieldErrors = useMemo<Partial<Record<keyof CreateForm, string>>>(() => {
    if (step !== "config") return {};
    const errs: Partial<Record<keyof CreateForm, string>> = {};
    if (!form.name.trim()) errs.name = "请填写数据源名称";
    if (!form.host.trim()) errs.host = "请填写主机地址";
    const portNum = Number(form.port);
    if (!form.port.trim()) {
      errs.port = "请填写端口";
    } else if (!Number.isInteger(portNum) || portNum < 1 || portNum > 65535) {
      errs.port = "端口需为 1-65535 的整数";
    }
    // MySQL/PostgreSQL 必须至少选一个 Drift 实例用于数据面注册
    if (driftSupported && form.driftInstanceIds.length === 0) {
      errs.driftInstanceIds = "请至少选择一个 Drift 实例";
    }
    return errs;
  }, [step, form, driftSupported]);

  const isValid = Object.keys(fieldErrors).length === 0;

  const handleClose = () => {
    if (submitting) return; // 提交中锁定关闭
    onClose();
  };

  const handleSubmit = async () => {
    if (!selectedType || !isValid) return;
    setSubmitting(true);
    try {
      const res = (await createMetadataDataSource({
        name: form.name.trim(),
        type: selectedType,
        host: form.host.trim(),
        port: Number(form.port),
        database: form.database.trim(),
        username: form.username.trim(),
        password: form.password,
        env: form.env,
        owner: form.owner.trim() || undefined,
        department: form.department.trim() || undefined,
        description: form.description.trim() || undefined,
        driftInstanceIds: driftSupported ? form.driftInstanceIds : undefined,
      })) as CreateMetadataDataSourceResult;

      // 缺口1：创建结果存入 state，展示明细弹窗（含每个实例注册成功/失败原因），不立即关闭。
      setResult(res);
      onCreated();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "创建数据源失败，请稍后重试");
    } finally {
      setSubmitting(false);
    }
  };

  // 结果弹窗「完成」：关闭整个 Modal
  const handleResultClose = () => {
    setResult(null);
    onClose();
  };

  // 缺口1补充：结果弹窗内对单个失败实例「重试注册」。
  // 复用补绑接口 registerDriftBinding（后端 upsert 覆盖 failed），成功后就地更新该行明细，不关闭弹窗。
  // 数据源 id 从 result.dataSource 取（后端 DataSource 结构体含 id json 字段）。
  const handleRetryBinding = async (instanceId: string) => {
    const dsId = (result?.dataSource as Record<string, unknown> | undefined)?.id as string | undefined;
    if (!dsId) {
      toast.error("未获取到数据源 ID，无法重试");
      return;
    }
    try {
      const reg = await registerDriftBinding(dsId, instanceId);
      // 用最新结果覆盖对应 binding（保持弹窗内其他明细不变）；registered 按任一实例成功聚合。
      setResult((prev) => prev ? {
        ...prev,
        driftRegistration: {
          ...prev.driftRegistration,
          registered: reg.bindings.some((b) => b.registered) || prev.driftRegistration.registered,
          bindings: prev.driftRegistration.bindings.map((b) =>
            b.instanceId === instanceId ? (reg.bindings.find((rb) => rb.instanceId === instanceId) ?? b) : b
          ),
          message: reg.message,
        },
      } : prev);
      if (reg.bindings.some((b) => b.registered)) {
        toast.success("重试注册成功");
      } else {
        toast(reg.bindings.find((b) => b.instanceId === instanceId)?.message || "重试未成功", { icon: "⚠️" });
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "重试注册失败");
    }
  };

  // 提交中不允许 ESC 关闭
  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Escape" && !submitting) onClose();
  };

  if (!open) return null;

  const inputCls = (hasError?: boolean) =>
    `w-full rounded-lg border bg-slate-900 px-3 py-2 text-sm text-white placeholder-slate-500 focus:outline-none ${
      hasError ? "border-red-500 focus:border-red-500" : "border-slate-700 focus:border-cyan-500"
    }`;

  // 缺口1：创建结果弹窗——展示数据源名 + Drift 注册汇总 + 每个实例注册明细（成功/失败原因）。
  // 取代原纯 toast，让部分失败可诊断。result 为 null 时不渲染。
  if (result) {
    const drift = result.driftRegistration;
    const dsName = (result.dataSource as Record<string, unknown>)?.name as string ?? "";
    return (
      <>
        <div className="fixed inset-0 z-40 bg-black/60 backdrop-blur-sm" />
        <div className="fixed left-1/2 top-1/2 z-50 w-[560px] -translate-x-1/2 -translate-y-1/2 rounded-2xl border border-slate-800 bg-slate-950 shadow-2xl">
          <div className="flex items-center justify-between border-b border-slate-800 px-6 py-4">
            <h3 className="text-lg font-semibold text-white">数据源已创建</h3>
            <button onClick={handleResultClose} className="rounded p-1 text-slate-400 hover:bg-slate-800 hover:text-white" aria-label="关闭">
              <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M6 18L18 6M6 6l12 12" /></svg>
            </button>
          </div>
          <div className="space-y-4 p-6">
            <div className="text-sm text-slate-300">
              数据源 <span className="font-mono font-medium text-white">{dsName}</span> 已创建成功。
            </div>
            {drift && (
              <div className={`rounded-lg border p-4 text-sm ${
                drift.registered
                  ? "border-emerald-500/30 bg-emerald-500/5 text-emerald-300"
                  : "border-amber-500/30 bg-amber-500/5 text-amber-300"
              }`}>
                <div className="flex items-center gap-2 font-medium">
                  {drift.registered ? (
                    <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M5 13l4 4L19 7" /></svg>
                  ) : (
                    <svg className="h-4 w-4" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 9v2m0 4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z" /></svg>
                  )}
                  Drift 注册：{drift.message}
                </div>
                {drift.bindings && drift.bindings.length > 0 && (
                  <div className="mt-3 space-y-1.5">
                    {drift.bindings.map((b) => {
                      const inst = driftInstances.find((i) => i.id === b.instanceId);
                      return (
                        <div key={b.instanceId} className="flex items-center justify-between rounded border border-slate-700 bg-slate-900/50 px-3 py-1.5 text-xs">
                          <span className="text-slate-300">
                            {inst?.name ?? b.instanceId}
                            {inst?.tags?.env && <span className="ml-1 text-slate-500">[{inst.tags.env}]</span>}
                          </span>
                          <span className="flex items-center gap-2">
                            <span className={b.registered ? "text-emerald-400" : "text-red-400"}>
                              {b.registered ? "✓ 已注册" : `✗ ${b.message}`}
                            </span>
                            {!b.registered && (
                              <button
                                onClick={() => void handleRetryBinding(b.instanceId)}
                                className="rounded border border-cyan-500/30 bg-cyan-500/10 px-2 py-0.5 text-[11px] text-cyan-300 hover:bg-cyan-500/20"
                              >
                                重试
                              </button>
                            )}
                          </span>
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>
            )}
          </div>
          <div className="flex justify-end gap-3 border-t border-slate-800 px-6 py-4">
            <button onClick={handleResultClose} className="rounded-lg bg-gradient-to-r from-cyan-500 to-blue-500 px-4 py-2 text-sm font-medium text-white">
              完成
            </button>
          </div>
        </div>
      </>
    );
  }

  return (
    <>
      <div
        className="fixed inset-0 z-40 bg-black/60 backdrop-blur-sm"
        onClick={handleClose}
        onKeyDown={onKeyDown}
        role="button"
        tabIndex={-1}
        aria-label="关闭弹窗"
      />
      <div className="fixed left-1/2 top-1/2 z-50 w-[720px] -translate-x-1/2 -translate-y-1/2 rounded-2xl border border-slate-800 bg-slate-950 shadow-2xl">
        {/* 头部：步骤指示 + 返回 + 关闭 */}
        <div className="flex items-center justify-between border-b border-slate-800 px-6 py-4">
          <div className="flex items-center gap-3">
            {step === "config" && (
              <button
                onClick={() => setStep("type")}
                disabled={submitting}
                className="rounded p-1 text-slate-400 hover:bg-slate-800 hover:text-white disabled:opacity-40"
                aria-label="返回类型选择"
              >
                <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                  <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M15 19l-7-7 7-7" />
                </svg>
              </button>
            )}
            <h3 className="text-lg font-semibold text-white">新建数据源</h3>
            <span className="text-xs text-slate-500">
              {step === "type" ? "步骤 1/2 · 选择类型" : "步骤 2/2 · 连接配置"}
            </span>
          </div>
          <button
            onClick={handleClose}
            disabled={submitting}
            className="rounded p-1 text-slate-400 hover:bg-slate-800 hover:text-white disabled:opacity-40"
            aria-label="关闭"
          >
            <svg className="h-5 w-5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
              <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
        </div>

        {/* 步骤 1：类型选择 */}
        {step === "type" ? (
          <div className="p-6">
            <div className="mb-5 text-sm text-slate-400">选择要接入的数据源类型</div>
            {typesLoading && <div className="mb-3 text-xs text-slate-500">加载中…</div>}

            {(() => {
              // 已接入 Drift 的类型：registrable !== false（包含 registrable=true 或未定义时默认已接入）
              const allTypes = supportedTypes.length > 0
                ? supportedTypes
                : (Object.keys(TYPE_ICONS) as DataSourceType[]).map((type) => ({
                    type, dbType: '', displayName: type, category: '', defaultPort: DEFAULT_PORTS[type] ?? 0,
                  } as SupportedDbTypeInfo));
              const connectedTypes = allTypes.filter((t) => t.registrable !== false);
              // 待接入：registrable === false 的类型 + TYPE_ICONS 中有但 API 未返回的类型
              const apiSet = new Set(allTypes.map((t) => t.type));
              const pendingTypes: SupportedDbTypeInfo[] = [
                ...allTypes.filter((t) => t.registrable === false),
                ...(Object.keys(TYPE_ICONS) as DataSourceType[])
                  .filter((type) => !apiSet.has(type))
                  .map((type) => ({
                    type, dbType: '', displayName: type,
                    category: '', defaultPort: DEFAULT_PORTS[type] ?? 0,
                    registrable: false,
                  } as SupportedDbTypeInfo)),
              ];

              return (
                <>
                  {/* 已接入 Drift 数据面 */}
                  <div className="mb-4 flex items-center gap-2">
                    <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
                    <span className="text-xs font-medium text-slate-300">已接入 Drift 数据面</span>
                    <span className="text-[10px] text-slate-600">支持代理测试与元数据同步</span>
                  </div>
                  <div className="grid grid-cols-5 gap-3">
                    {connectedTypes.map((st) => {
                      const type = st.type as DataSourceType;
                      const config = TYPE_ICONS[type] ?? TYPE_ICONS.MySQL;
                      const TypeIcon = config.Icon;
                      const selected = selectedType === type;
                      return (
                        <button
                          key={type}
                          onClick={() => setSelectedType(type)}
                          onDoubleClick={() => pickTypeAndAdvance(type)}
                          className={`group flex flex-col items-center rounded-xl border bg-gradient-to-br ${config.bg} p-4 transition hover:scale-105 ${
                            selected ? "border-cyan-500 ring-2 ring-cyan-500/40" : "border-slate-800 hover:border-cyan-500/50"
                          }`}
                        >
                          <TypeIcon className="h-7 w-7 text-slate-100" />
                          <div className="mt-2 text-sm font-medium text-white">{st.displayName ?? type}</div>
                          <div className="mt-1 flex items-center gap-1 text-[10px]">
                            {selected ? (
                              <span className="text-cyan-300">已选中</span>
                            ) : (
                              <>
                                {st.category && <span className="text-slate-500">{st.category}</span>}
                                {st.category && <span className="h-1 w-1 rounded-full bg-emerald-500/60" />}
                                <span className="text-emerald-400">Drift</span>
                              </>
                            )}
                          </div>
                        </button>
                      );
                    })}
                  </div>

                  {/* 待接入 */}
                  {pendingTypes.length > 0 && (
                    <>
                      <div className="mb-4 mt-6 flex items-center gap-2">
                        <span className="h-1.5 w-1.5 rounded-full bg-amber-400/60" />
                        <span className="text-xs font-medium text-slate-500">待接入</span>
                        <span className="text-[10px] text-slate-600">Drift 数据面暂未支持，可先创建连接信息</span>
                      </div>
                      <div className="grid grid-cols-5 gap-3">
                        {pendingTypes.map((type) => {
                          const config = TYPE_ICONS[type];
                          const TypeIcon = config.Icon;
                          const selected = selectedType === type;
                          return (
                            <button
                              key={type}
                              onClick={() => setSelectedType(type)}
                              onDoubleClick={() => pickTypeAndAdvance(type)}
                              className={`group flex flex-col items-center rounded-xl border p-4 transition hover:scale-105 ${
                                selected
                                  ? "border-cyan-500 ring-2 ring-cyan-500/40 bg-slate-800/40"
                                  : "border-slate-800 bg-slate-800/20 opacity-60 hover:opacity-90 hover:border-slate-600"
                              }`}
                            >
                              <TypeIcon className="h-7 w-7 text-slate-400" />
                              <div className="mt-2 text-sm font-medium text-slate-300">{type}</div>
                              <div className="mt-1 text-[10px]">
                                {selected ? (
                                  <span className="text-cyan-300">已选中</span>
                                ) : (
                                  <span className="text-amber-500/70">待接入</span>
                                )}
                              </div>
                            </button>
                          );
                        })}
                      </div>
                    </>
                  )}
                </>
              );
            })()}

            {/* 选中待接入类型时的内联提示 */}
            {selectedType && !supportedTypes.some((t) => t.type === selectedType && t.registrable !== false) && (
              <div className="mt-4 rounded-lg border border-amber-500/30 bg-amber-500/5 px-4 py-3 text-xs text-amber-300">
                <span className="font-medium">{selectedType}</span> 暂未接入 Drift 数据面，创建后「测试连接」和元数据同步暂不可用。如需代理能力，请联系管理员接入。
              </div>
            )}

            <div className="mt-5 rounded-lg border border-slate-800 bg-slate-900/40 p-4">
              <div className="flex items-start gap-2">
                <svg className="mt-0.5 h-4 w-4 shrink-0 text-cyan-400" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                  <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
                </svg>
                <div className="text-xs text-slate-400">
                  <div className="text-slate-300">接入说明</div>
                  <div className="mt-1">已接入 Drift 的类型将通过数据面代理执行连接测试与元数据同步，密码写入 mini-vault。待接入类型仅保存连接信息，后续 Drift 支持后可一键补绑。</div>
                </div>
              </div>
            </div>
          </div>
        ) : (
          /* 步骤 2：连接配置 */
          <div className="p-6">
            {selectedType && (
              <div className="mb-4 flex items-center gap-2 text-sm text-slate-300">
                {(() => { const cfg = TYPE_ICONS[selectedType] ?? TYPE_ICONS.MySQL; const TI = cfg.Icon; return <TI className="h-4 w-4 text-cyan-400" />; })()}
                <span>已选类型：<span className="font-medium text-white">{selectedType}</span></span>
                <span className="text-slate-500">· 默认端口 {supportedTypes.find((t) => t.type === selectedType)?.defaultPort ?? DEFAULT_PORTS[selectedType] ?? '-'}</span>
              </div>
            )}
            <div className="grid grid-cols-2 gap-4">
              <label className="col-span-2 block">
                <span className="mb-1 block text-xs text-slate-400">数据源名称 *</span>
                <input
                  value={form.name}
                  onChange={(e) => updateField("name", e.target.value)}
                  placeholder="如 prod-mysql-trade"
                  className={inputCls(!!fieldErrors.name)}
                />
                {fieldErrors.name && <span className="mt-1 block text-xs text-red-400">{fieldErrors.name}</span>}
              </label>

              <label className="block">
                <span className="mb-1 block text-xs text-slate-400">主机地址 *</span>
                <input
                  value={form.host}
                  onChange={(e) => updateField("host", e.target.value)}
                  placeholder="10.20.30.101"
                  className={inputCls(!!fieldErrors.host)}
                />
                {fieldErrors.host && <span className="mt-1 block text-xs text-red-400">{fieldErrors.host}</span>}
              </label>

              <label className="block">
                <span className="mb-1 block text-xs text-slate-400">端口 *</span>
                <input
                  value={form.port}
                  onChange={(e) => updateField("port", e.target.value.replace(/[^0-9]/g, ""))}
                  placeholder="3306"
                  inputMode="numeric"
                  className={inputCls(!!fieldErrors.port)}
                />
                {fieldErrors.port && <span className="mt-1 block text-xs text-red-400">{fieldErrors.port}</span>}
              </label>

              {/* 按类型显隐/改标签的数据库字段（未覆盖的类型默认需要数据库字段） */}
              {selectedType && (NEEDS_DATABASE[selectedType] ?? true) && (
                <label className="block">
                  <span className="mb-1 block text-xs text-slate-400">{databaseFieldLabel(selectedType)}</span>
                  <input
                    value={form.database}
                    onChange={(e) => updateField("database", e.target.value)}
                    placeholder={databaseFieldPlaceholder(selectedType)}
                    className={inputCls(false)}
                  />
                </label>
              )}

              <label className="block">
                <span className="mb-1 block text-xs text-slate-400">环境</span>
                <select
                  value={form.env}
                  onChange={(e) => updateField("env", e.target.value)}
                  className={inputCls(false)}
                >
                  {ENV_OPTIONS.map((env) => (
                    <option key={env} value={env}>{env}</option>
                  ))}
                </select>
              </label>

              {/* Drift 数据面注册区块：MySQL/PostgreSQL 接入 Drift（实例选择独立于 env/tags，必须至少选一个）；其余类型显式提示不可用 */}
              {driftSupported ? (
                <label className="col-span-2 block">
                  <span className="mb-1 block text-xs text-slate-400">
                    Drift 实例 <span className="text-red-400">*</span>
                    <span className="ml-1 text-slate-500">（多选，用于冗余/负载均衡，与数据源环境无关）</span>
                  </span>
                  {instancesLoading ? (
                    <div className="rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-slate-500">加载实例中...</div>
                  ) : driftInstances.length === 0 ? (
                    <div className="rounded-lg border border-amber-500/30 bg-amber-500/5 px-3 py-2 text-xs text-amber-300">
                      当前无可用 Drift 实例。请先在「系统管理 → 数据面集成」中添加 Drift 实例后再创建数据源。
                    </div>
                  ) : (
                    <div className="flex flex-wrap gap-2 rounded-lg border border-slate-700 bg-slate-900 px-3 py-2">
                      {driftInstances.map((inst) => {
                        const checked = form.driftInstanceIds.includes(inst.id);
                        return (
                          <button
                            key={inst.id}
                            type="button"
                            onClick={() => toggleInstance(inst.id)}
                            className={`rounded-md border px-2 py-1 text-xs transition ${
                              checked
                                ? "border-cyan-500 bg-cyan-500/10 text-cyan-300"
                                : "border-slate-700 bg-slate-800/50 text-slate-400 hover:border-cyan-500/50"
                            }`}
                          >
                            {inst.name}
                            {inst.tags?.env && <span className="ml-1 text-[10px] opacity-70">[{inst.tags.env}]</span>}
                          </button>
                        );
                      })}
                    </div>
                  )}
                  {fieldErrors.driftInstanceIds && <span className="mt-1 block text-xs text-red-400">{fieldErrors.driftInstanceIds}</span>}
                </label>
              ) : (
                // 非 MySQL/PostgreSQL 类型显式提示 Drift 不可用
                <div className="col-span-2 rounded-lg border border-amber-500/30 bg-amber-500/5 px-3 py-2 text-xs text-amber-300">
                  该类型暂未接入 Drift 数据面：创建后「测试连接」/元数据同步暂不可用。
                </div>
              )}

              <label className="block">
                <span className="mb-1 block text-xs text-slate-400">用户名</span>
                <input
                  value={form.username}
                  onChange={(e) => updateField("username", e.target.value)}
                  placeholder="root"
                  className={inputCls(false)}
                />
              </label>

              <label className="block">
                <span className="mb-1 block text-xs text-slate-400">密码</span>
                <div className="relative">
                  <input
                    type={showPassword ? "text" : "password"}
                    value={form.password}
                    onChange={(e) => updateField("password", e.target.value)}
                    placeholder="••••••"
                    className={inputCls(false)}
                  />
                  <button
                    type="button"
                    onClick={() => setShowPassword((v) => !v)}
                    className="absolute right-2 top-1/2 -translate-y-1/2 text-slate-400 hover:text-white"
                    aria-label={showPassword ? "隐藏密码" : "显示密码"}
                  >
                    {showPassword ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                  </button>
                </div>
              </label>

              <label className="block">
                <span className="mb-1 block text-xs text-slate-400">负责人</span>
                <input
                  value={form.owner}
                  onChange={(e) => updateField("owner", e.target.value)}
                  placeholder="选填"
                  className={inputCls(false)}
                />
              </label>
              <label className="block">
                <span className="mb-1 block text-xs text-slate-400">所属部门</span>
                <input
                  value={form.department}
                  onChange={(e) => updateField("department", e.target.value)}
                  placeholder="选填"
                  className={inputCls(false)}
                />
              </label>

              <label className="col-span-2 block">
                <span className="mb-1 block text-xs text-slate-400">描述</span>
                <input
                  value={form.description}
                  onChange={(e) => updateField("description", e.target.value)}
                  placeholder="选填，数据源用途说明"
                  className={inputCls(false)}
                />
              </label>
            </div>
          </div>
        )}

        {/* 底部操作 */}
        <div className="flex justify-end gap-3 border-t border-slate-800 px-6 py-4">
          <button
            onClick={handleClose}
            disabled={submitting}
            className="rounded-lg border border-slate-700 bg-slate-800/50 px-4 py-2 text-sm text-slate-300 hover:bg-slate-800 disabled:opacity-40"
          >
            取消
          </button>
          {step === "type" ? (
            <button
              onClick={() => selectedType && pickTypeAndAdvance(selectedType)}
              disabled={!selectedType}
              className="rounded-lg bg-gradient-to-r from-cyan-500 to-blue-500 px-4 py-2 text-sm font-medium text-white disabled:cursor-not-allowed disabled:opacity-40"
            >
              继续配置
            </button>
          ) : (
            <button
              onClick={() => void handleSubmit()}
              disabled={!isValid || submitting}
              className="rounded-lg bg-gradient-to-r from-cyan-500 to-blue-500 px-4 py-2 text-sm font-medium text-white disabled:cursor-not-allowed disabled:opacity-60"
            >
              {submitting ? "提交中..." : "创建数据源"}
            </button>
          )}
        </div>
      </div>
    </>
  );
}
