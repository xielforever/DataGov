// 系统管理 → 标签词表（受控词表）
//
// 管理 Drift 标签的受控词表：预定义允许的标签键（env/region/cloud）及每键的可选值。
// drift_instances.tags 仍是开放 jsonb，词表只约束 UI 可选项（建议域）。
//
// 两层结构（照 CodeManage 主表 + 详情抽屉范式）：
//   - 主列表：标签键表格（键 ID / 展示名 / 值数量 / 描述 / 编辑删除）
//   - 点行打开抽屉：该键的可选值子表（值 / 展示标签 / 排序 / 增删改）
//   - 顶部「新增标签键」按钮 + 键/值各自的 Modal 表单 + 删除确认

import { useCallback, useEffect, useState } from "react";
import toast from "react-hot-toast";
import { ChevronRight, Pencil, Plus, RefreshCw, Trash2 } from "lucide-react";
import Breadcrumb from "../../components/common/Breadcrumb";
import ErrorFallback from "../../components/common/ErrorFallback";
import { CardSkeleton } from "../../components/common/Skeleton";
import {
  createTagKey,
  createTagValue,
  deleteTagKey,
  deleteTagValue,
  fetchTagDictionary,
  updateTagKey,
  updateTagValue,
} from "../../services/api";
import type { TagKey, TagKeyWithValues, TagValue } from "../../types/api";

export default function TagDictionary() {
  const [dictionary, setDictionary] = useState<TagKeyWithValues[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false);

  // 详情抽屉（某键的可选值）
  const [currentKey, setCurrentKey] = useState<TagKeyWithValues | null>(null);
  const [isDrawerOpen, setIsDrawerOpen] = useState(false);

  // 键 Modal
  const [isKeyModalOpen, setIsKeyModalOpen] = useState(false);
  const [keyModalMode, setKeyModalMode] = useState<"create" | "edit">("create");
  const [keyForm, setKeyForm] = useState<Partial<TagKey>>({});
  const [keySaving, setKeySaving] = useState(false);

  // 值 Modal
  const [isValueModalOpen, setIsValueModalOpen] = useState(false);
  const [valueModalMode, setValueModalMode] = useState<"create" | "edit">("create");
  const [valueForm, setValueForm] = useState<Partial<TagValue>>({});
  const [valueSaving, setValueSaving] = useState(false);

  // 删除确认
  const [keyToDelete, setKeyToDelete] = useState<TagKeyWithValues | null>(null);
  const [valueToDelete, setValueToDelete] = useState<TagValue | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(false);
    try {
      const data = (await fetchTagDictionary()) as TagKeyWithValues[];
      setDictionary(data);
    } catch {
      setError(true);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  // 打开抽屉查看某键的值。
  const openDrawer = (kw: TagKeyWithValues) => {
    setCurrentKey(kw);
    setIsDrawerOpen(true);
  };

  // ---- 键 CRUD ----
  const openCreateKey = () => {
    setKeyModalMode("create");
    setKeyForm({ sortOrder: dictionary.length + 1 });
    setIsKeyModalOpen(true);
  };
  const openEditKey = (kw: TagKeyWithValues) => {
    setKeyModalMode("edit");
    setKeyForm({ ...kw });
    setIsKeyModalOpen(true);
  };
  const submitKey = async () => {
    const { id, name, description, sortOrder } = keyForm;
    if (keyModalMode === "create" && !id?.trim()) {
      toast.error("请填写标签键");
      return;
    }
    if (!name?.trim()) {
      toast.error("请填写展示名");
      return;
    }
    setKeySaving(true);
    try {
      const payload = { name, description, sortOrder };
      if (keyModalMode === "create") {
        await createTagKey({ id, ...payload });
        toast.success("标签键已创建");
      } else if (id) {
        await updateTagKey(id, payload);
        toast.success("标签键已更新");
      }
      setIsKeyModalOpen(false);
      setKeyForm({});
      await loadData();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "标签键保存失败");
    } finally {
      setKeySaving(false);
    }
  };
  const confirmDeleteKey = async () => {
    if (!keyToDelete) return;
    try {
      await deleteTagKey(keyToDelete.id);
      toast.success("标签键已删除（含其全部可选值）");
      setKeyToDelete(null);
      await loadData();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "标签键删除失败");
    }
  };

  // ---- 值 CRUD（按 currentKey 作用域）----
  const openCreateValue = () => {
    if (!currentKey) return;
    setValueModalMode("create");
    setValueForm({ keyId: currentKey.id, sortOrder: (currentKey.values.length ?? 0) + 1 });
    setIsValueModalOpen(true);
  };
  const openEditValue = (v: TagValue) => {
    setValueModalMode("edit");
    setValueForm({ ...v });
    setIsValueModalOpen(true);
  };
  const submitValue = async () => {
    if (!currentKey) return;
    const { id, value, label, sortOrder } = valueForm;
    if (!value?.trim()) {
      toast.error("请填写标签值");
      return;
    }
    setValueSaving(true);
    try {
      const payload = { value, label, sortOrder };
      if (valueModalMode === "create") {
        await createTagValue(currentKey.id, payload);
        toast.success("标签值已创建");
      } else if (id) {
        await updateTagValue(id, payload);
        toast.success("标签值已更新");
      }
      setIsValueModalOpen(false);
      setValueForm({});
      // 刷新：重新拉全量字典，同步抽屉与主表值数量。
      const data = (await fetchTagDictionary()) as TagKeyWithValues[];
      setDictionary(data);
      const updated = data.find((k) => k.id === currentKey.id);
      if (updated) setCurrentKey(updated);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "标签值保存失败");
    } finally {
      setValueSaving(false);
    }
  };
  const confirmDeleteValue = async () => {
    if (!valueToDelete || !currentKey) return;
    try {
      await deleteTagValue(valueToDelete.id);
      toast.success("标签值已删除");
      setValueToDelete(null);
      const data = (await fetchTagDictionary()) as TagKeyWithValues[];
      setDictionary(data);
      const updated = data.find((k) => k.id === currentKey.id);
      if (updated) setCurrentKey(updated);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "标签值删除失败");
    }
  };

  if (error) {
    return <ErrorFallback onRetry={() => void loadData()} />;
  }
  if (loading) {
    return (
      <div className="space-y-6">
        <CardSkeleton />
      </div>
    );
  }

  const inputCls = "w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-white placeholder-slate-500 focus:border-cyan-500 focus:outline-none";

  return (
    <div className="space-y-6">
      {/* 标题区 */}
      <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
        <div>
          <Breadcrumb items={[{ label: "系统管理" }, { label: "标签词表" }]} />
          <h1 className="flex flex-wrap items-center gap-3 text-2xl font-semibold text-white">
            标签词表
            <span className="rounded-md border border-cyan-500/30 bg-cyan-500/10 px-2 py-0.5 text-xs text-cyan-300">
              {dictionary.length} 个标签键
            </span>
          </h1>
          <p className="mt-1 max-w-3xl text-sm text-slate-400">
            管理 Drift 实例标签的受控词表（键 + 每键可选值）。词表约束数据面集成页的标签可选项，实例已存在的非词表标签不会被强制清除。
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button
            onClick={() => void loadData()}
            className="inline-flex items-center gap-2 rounded-lg border border-slate-700 bg-slate-900 px-4 py-2 text-sm text-slate-300 hover:bg-slate-800"
          >
            <RefreshCw className="h-4 w-4" />
            刷新
          </button>
          <button
            onClick={openCreateKey}
            className="inline-flex items-center gap-1.5 rounded-lg bg-cyan-500/15 border border-cyan-500/30 px-3 py-2 text-sm text-cyan-300 hover:bg-cyan-500/25 transition"
          >
            <Plus className="h-4 w-4" />
            新增标签键
          </button>
        </div>
      </div>

      {/* 标签键主列表 */}
      <section className="overflow-hidden rounded-lg border border-slate-800 bg-slate-900/60">
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-slate-800 bg-slate-900/60 text-left text-xs text-slate-500">
              <th className="px-4 py-2 font-medium">键</th>
              <th className="px-4 py-2 font-medium">展示名</th>
              <th className="px-4 py-2 font-medium text-center">可选值数</th>
              <th className="px-4 py-2 font-medium">描述</th>
              <th className="px-4 py-2 font-medium text-right">操作</th>
            </tr>
          </thead>
          <tbody>
            {dictionary.map((kw) => (
              <tr key={kw.id} className="group cursor-pointer border-b border-slate-800/60 last:border-0 hover:bg-slate-800/30 transition">
                <td className="px-4 py-3" onClick={() => openDrawer(kw)}>
                  <div className="flex items-center gap-1.5 font-mono text-slate-200 group-hover:text-cyan-400">
                    {kw.id}
                    <ChevronRight className="h-3.5 w-3.5 text-slate-600 group-hover:text-cyan-500" />
                  </div>
                </td>
                <td className="px-4 py-3 text-slate-200" onClick={() => openDrawer(kw)}>{kw.name}</td>
                <td className="px-4 py-3 text-center" onClick={() => openDrawer(kw)}>
                  <span className="inline-flex h-6 min-w-[24px] items-center justify-center rounded-full border border-slate-700 bg-slate-800 px-2 text-xs text-slate-300 group-hover:border-cyan-500/30 group-hover:text-cyan-400">
                    {kw.values.length}
                  </span>
                </td>
                <td className="max-w-xs px-4 py-3 text-xs text-slate-500" onClick={() => openDrawer(kw)}>{kw.description || "—"}</td>
                <td className="px-4 py-3 text-right">
                  <div className="flex justify-end gap-2 opacity-0 group-hover:opacity-100 transition">
                    <button onClick={(e) => { e.stopPropagation(); openEditKey(kw); }} className="inline-flex items-center gap-1 text-xs text-cyan-400 hover:text-cyan-300">
                      <Pencil className="h-3.5 w-3.5" />编辑
                    </button>
                    <button onClick={(e) => { e.stopPropagation(); setKeyToDelete(kw); }} className="inline-flex items-center gap-1 text-xs text-red-400 hover:text-red-300">
                      <Trash2 className="h-3.5 w-3.5" />删除
                    </button>
                  </div>
                </td>
              </tr>
            ))}
            {dictionary.length === 0 && (
              <tr>
                <td colSpan={5} className="px-4 py-10 text-center text-sm text-slate-500">暂无标签键，点击「新增标签键」创建。</td>
              </tr>
            )}
          </tbody>
        </table>
      </section>

      {/* 标签值详情抽屉 */}
      {isDrawerOpen && currentKey && (
        <div className="fixed inset-0 z-50 flex">
          <div className="flex-1 bg-black/60 backdrop-blur-sm" onClick={() => setIsDrawerOpen(false)} />
          <div className="flex w-full max-w-[560px] flex-col border-l border-slate-800 bg-slate-950 shadow-2xl">
            {/* 抽屉头 */}
            <div className="flex items-start justify-between border-b border-slate-800 p-5">
              <div>
                <div className="flex items-center gap-2">
                  <span className="font-mono text-cyan-400 rounded border border-cyan-500/20 bg-cyan-500/10 px-1.5 py-0.5 text-xs">{currentKey.id}</span>
                  <h2 className="text-lg font-semibold text-white">{currentKey.name}</h2>
                </div>
                {currentKey.description && <p className="mt-1 text-xs text-slate-500">{currentKey.description}</p>}
              </div>
              <button onClick={() => setIsDrawerOpen(false)} className="rounded p-1 text-slate-400 hover:bg-slate-800 hover:text-white">✕</button>
            </div>
            {/* 抽屉体：值列表 */}
            <div className="flex-1 overflow-y-auto p-5">
              <div className="mb-3 flex items-center justify-between">
                <h3 className="text-sm font-semibold text-white">可选值（{currentKey.values.length}）</h3>
                <button onClick={openCreateValue} className="inline-flex items-center gap-1 text-xs text-cyan-400 hover:text-cyan-300">
                  <Plus className="h-3.5 w-3.5" />添加值
                </button>
              </div>
              <div className="overflow-hidden rounded-lg border border-slate-800">
                <table className="w-full text-sm">
                  <thead>
                    <tr className="border-b border-slate-800 bg-slate-900/60 text-left text-xs text-slate-500">
                      <th className="px-3 py-2 font-medium">值</th>
                      <th className="px-3 py-2 font-medium">展示标签</th>
                      <th className="px-3 py-2 font-medium text-right">操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {currentKey.values.map((v) => (
                      <tr key={v.id} className="group border-b border-slate-800/60 last:border-0 hover:bg-slate-800/30">
                        <td className="px-3 py-2.5 font-mono text-cyan-400">{v.value}</td>
                        <td className="px-3 py-2.5 text-slate-300">{v.label || "—"}</td>
                        <td className="px-3 py-2.5 text-right">
                          <div className="flex justify-end gap-2 opacity-0 group-hover:opacity-100 transition">
                            <button onClick={() => openEditValue(v)} className="text-xs text-cyan-400 hover:text-cyan-300">编辑</button>
                            <button onClick={() => setValueToDelete(v)} className="text-xs text-red-400 hover:text-red-300">删除</button>
                          </div>
                        </td>
                      </tr>
                    ))}
                    {currentKey.values.length === 0 && (
                      <tr><td colSpan={3} className="px-3 py-6 text-center text-xs text-slate-500">暂无可选值</td></tr>
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* 锺键表单 Modal */}
      {isKeyModalOpen && (
        <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/60 backdrop-blur-sm">
          <div className="w-[480px] rounded-2xl border border-slate-800 bg-slate-950 shadow-2xl">
            <div className="flex items-center justify-between border-b border-slate-800 px-6 py-4">
              <h3 className="text-lg font-semibold text-white">{keyModalMode === "create" ? "新增标签键" : "编辑标签键"}</h3>
              <button onClick={() => { setIsKeyModalOpen(false); setKeyForm({}); }} className="rounded p-1 text-slate-400 hover:bg-slate-800 hover:text-white">✕</button>
            </div>
            <div className="space-y-4 p-6">
              <div>
                <label className="mb-1.5 block text-xs font-medium text-slate-400">键名 <span className="text-red-400">*</span></label>
                <input
                  type="text" value={keyForm.id ?? ""} disabled={keyModalMode === "edit"}
                  onChange={(e) => setKeyForm({ ...keyForm, id: e.target.value })}
                  className={inputCls + (keyModalMode === "edit" ? " opacity-50" : "")}
                  placeholder="如 env / region / cloud"
                />
                <p className="mt-1 text-[11px] text-slate-500">键名作主键，创建后不可修改。</p>
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-medium text-slate-400">展示名 <span className="text-red-400">*</span></label>
                <input type="text" value={keyForm.name ?? ""} onChange={(e) => setKeyForm({ ...keyForm, name: e.target.value })} className={inputCls} placeholder="如 环境 / 地域" />
              </div>
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label className="mb-1.5 block text-xs font-medium text-slate-400">排序</label>
                  <input type="number" value={keyForm.sortOrder ?? 0} onChange={(e) => setKeyForm({ ...keyForm, sortOrder: parseInt(e.target.value) || 0 })} className={inputCls} />
                </div>
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-medium text-slate-400">描述</label>
                <textarea value={keyForm.description ?? ""} onChange={(e) => setKeyForm({ ...keyForm, description: e.target.value })} rows={2} className={inputCls} placeholder="选填" />
              </div>
            </div>
            <div className="flex justify-end gap-3 border-t border-slate-800 px-6 py-4">
              <button onClick={() => { setIsKeyModalOpen(false); setKeyForm({}); }} className="rounded-lg border border-slate-700 bg-slate-800/50 px-4 py-2 text-sm text-slate-300 hover:bg-slate-800">取消</button>
              <button onClick={submitKey} disabled={keySaving} className="rounded-lg bg-gradient-to-r from-cyan-500 to-blue-500 px-4 py-2 text-sm font-medium text-white shadow-lg shadow-cyan-500/20 hover:shadow-cyan-500/40 disabled:opacity-50 disabled:cursor-not-allowed">
                {keySaving ? "保存中..." : "保存"}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* 标签值表单 Modal */}
      {isValueModalOpen && (
        <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/60 backdrop-blur-sm">
          <div className="w-[440px] rounded-2xl border border-slate-800 bg-slate-950 shadow-2xl">
            <div className="flex items-center justify-between border-b border-slate-800 px-6 py-4">
              <h3 className="text-lg font-semibold text-white">{valueModalMode === "create" ? `为「${currentKey?.name}」添加值` : "编辑标签值"}</h3>
              <button onClick={() => { setIsValueModalOpen(false); setValueForm({}); }} className="rounded p-1 text-slate-400 hover:bg-slate-800 hover:text-white">✕</button>
            </div>
            <div className="space-y-4 p-6">
              <div>
                <label className="mb-1.5 block text-xs font-medium text-slate-400">值 <span className="text-red-400">*</span></label>
                <input type="text" value={valueForm.value ?? ""} onChange={(e) => setValueForm({ ...valueForm, value: e.target.value })} className={inputCls} placeholder="如 dev / cn / aliyun" />
              </div>
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label className="mb-1.5 block text-xs font-medium text-slate-400">展示标签</label>
                  <input type="text" value={valueForm.label ?? ""} onChange={(e) => setValueForm({ ...valueForm, label: e.target.value })} className={inputCls} placeholder="如 开发 / 国内" />
                </div>
                <div>
                  <label className="mb-1.5 block text-xs font-medium text-slate-400">排序</label>
                  <input type="number" value={valueForm.sortOrder ?? 0} onChange={(e) => setValueForm({ ...valueForm, sortOrder: parseInt(e.target.value) || 0 })} className={inputCls} />
                </div>
              </div>
            </div>
            <div className="flex justify-end gap-3 border-t border-slate-800 px-6 py-4">
              <button onClick={() => { setIsValueModalOpen(false); setValueForm({}); }} className="rounded-lg border border-slate-700 bg-slate-800/50 px-4 py-2 text-sm text-slate-300 hover:bg-slate-800">取消</button>
              <button onClick={submitValue} disabled={valueSaving} className="rounded-lg bg-gradient-to-r from-cyan-500 to-blue-500 px-4 py-2 text-sm font-medium text-white shadow-lg shadow-cyan-500/20 hover:shadow-cyan-500/40 disabled:opacity-50 disabled:cursor-not-allowed">
                {valueSaving ? "保存中..." : "保存"}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* 键删除确认 */}
      {keyToDelete && (
        <div className="fixed inset-0 z-[70] flex items-center justify-center bg-black/60 backdrop-blur-sm">
          <div className="w-96 rounded-2xl border border-slate-800 bg-slate-950 p-6 text-center shadow-2xl">
            <div className="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-full bg-red-500/20 text-red-400">
              <Trash2 className="h-6 w-6" />
            </div>
            <h3 className="mb-2 text-lg font-semibold text-white">确认删除标签键？</h3>
            <p className="mb-6 text-sm text-slate-400">
              将删除键 <strong className="text-slate-200">{keyToDelete.name}（{keyToDelete.id}）</strong> 及其 {keyToDelete.values.length} 个可选值，该操作不可恢复。
            </p>
            <div className="flex justify-center gap-3">
              <button onClick={() => setKeyToDelete(null)} className="rounded-lg border border-slate-700 bg-slate-800/50 px-4 py-2 text-sm text-slate-300 hover:bg-slate-800">取消</button>
              <button onClick={confirmDeleteKey} className="rounded-lg bg-red-500 px-4 py-2 text-sm font-medium text-white hover:bg-red-600">确认删除</button>
            </div>
          </div>
        </div>
      )}

      {/* 值删除确认 */}
      {valueToDelete && (
        <div className="fixed inset-0 z-[70] flex items-center justify-center bg-black/60 backdrop-blur-sm">
          <div className="w-96 rounded-2xl border border-slate-800 bg-slate-950 p-6 text-center shadow-2xl">
            <div className="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-full bg-red-500/20 text-red-400">
              <Trash2 className="h-6 w-6" />
            </div>
            <h3 className="mb-2 text-lg font-semibold text-white">确认删除标签值？</h3>
            <p className="mb-6 text-sm text-slate-400">
              将删除值 <strong className="text-slate-200">{valueToDelete.value}</strong>，该操作不可恢复。
            </p>
            <div className="flex justify-center gap-3">
              <button onClick={() => setValueToDelete(null)} className="rounded-lg border border-slate-700 bg-slate-800/50 px-4 py-2 text-sm text-slate-300 hover:bg-slate-800">取消</button>
              <button onClick={confirmDeleteValue} className="rounded-lg bg-red-500 px-4 py-2 text-sm font-medium text-white hover:bg-red-600">确认删除</button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
