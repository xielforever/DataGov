// 共享审计/操作导出任务面板。
// 抽自 AuditLog/OperationLog 两页的「审计导出任务」section。
// 两页导出卡片结构高度相似（标题 + 状态徽章 + scope 文本 + Metric 网格 + 下载按钮），
// 仅状态枚举与个别字段命名不同，故统一为通用卡片 + 调用方注入状态配置与指标。
//
// 设计：导出项用泛型 T 承载，由调用方通过 props 把异构字段映射成统一展示模型，
// 既消除重复 DOM 骨架，又保留两页各自的导出状态枚举与字段差异。

import type { ReactNode } from "react";
import { Download, XCircle } from "lucide-react";
import { Metric } from "./KpiCard";

export interface ExportJobViewModel {
  id: string;
  /** 卡片标题 */
  name: string;
  /** 副标题（如 "申请人 · 格式" 或 "创建人 · 创建时间"） */
  subtitle: string;
  /** 范围描述文本 */
  scope: string;
  /** 是否可下载（决定下载按钮态） */
  downloadable: boolean;
}

export interface ExportJobPanelProps<T> {
  /** section 标题图标（lucide 图标组件） */
  icon: React.ComponentType<{ className?: string }>;
  /** section 标题 */
  title: string;
  /** section 副标题 */
  description: string;
  /** 图标强调色，例如 "text-cyan-300" */
  iconTone?: string;
  /** 卡片网格列定义，默认双列 */
  gridClassName?: string;
  /** 导出项原始列表 */
  jobs: T[];
  /** 把原始项映射成统一展示模型 */
  toViewModel: (job: T) => ExportJobViewModel;
  /** 状态徽章节点（由调用方按各自状态枚举渲染） */
  renderStatusBadge: (job: T) => ReactNode;
  /** 额外的指标行（如 创建/过期时间 或 格式/行数），由调用方注入 Metric[] */
  renderMetrics?: (job: T) => ReactNode;
  /** 点击下载回调（仅当 downloadable 为 true 时可点） */
  onDownload?: (job: T) => void;
}

export function ExportJobPanel<T>({
  icon: Icon,
  title,
  description,
  iconTone = "text-cyan-300",
  gridClassName = "grid gap-3 p-4 xl:grid-cols-2",
  jobs,
  toViewModel,
  renderStatusBadge,
  renderMetrics,
  onDownload,
}: ExportJobPanelProps<T>) {
  return (
    <section className="rounded-lg border border-slate-800 bg-slate-900/60">
      <div className="border-b border-slate-800 p-4">
        <h2 className="flex items-center gap-2 text-sm font-medium text-white">
          <Icon className={`h-4 w-4 ${iconTone}`} />
          {title}
        </h2>
        <p className="mt-1 text-xs text-slate-500">{description}</p>
      </div>
      <div className={gridClassName}>
        {jobs.map((job) => {
          const vm = toViewModel(job);
          return (
            <article key={vm.id} className="rounded-lg border border-slate-800 bg-slate-950/60 p-4">
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0">
                  {renderStatusBadge(job)}
                  <h3 className="mt-2 text-sm font-medium text-white">{vm.name}</h3>
                  <div className="mt-1 text-xs text-slate-500">{vm.subtitle}</div>
                </div>
                <button
                  type="button"
                  onClick={() => vm.downloadable && onDownload?.(job)}
                  disabled={!vm.downloadable}
                  className="rounded-md p-1.5 text-slate-400 hover:bg-slate-800 hover:text-white disabled:cursor-not-allowed disabled:opacity-40"
                  title={vm.downloadable ? "下载" : "暂不可下载"}
                >
                  {vm.downloadable ? <Download className="h-4 w-4" /> : <XCircle className="h-4 w-4" />}
                </button>
              </div>
              <p className="mt-3 text-xs leading-5 text-slate-400">{vm.scope}</p>
              {renderMetrics && (
                <div className="mt-3 grid grid-cols-2 gap-2 text-xs">{renderMetrics(job)}</div>
              )}
            </article>
          );
        })}
        {jobs.length === 0 && (
          <div className="col-span-full rounded-lg border border-slate-800 bg-slate-950/60 p-8 text-center text-sm text-slate-500">
            暂无导出任务
          </div>
        )}
      </div>
    </section>
  );
}

export { Metric };
