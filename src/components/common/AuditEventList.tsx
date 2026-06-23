// 共享审计/操作事件列表容器。
// 抽自 AuditLog/OperationLog 两页：封装「分页切片 + 分页器 + 空状态 + 加载骨架」的通用骨架。
// 事件卡片渲染差异较大（AuditLog 的 traceId/detail 行 vs OperationLog 的可点击选中+Metric 网格），
// 故卡片本体由调用方通过 renderItem 注入，避免破坏各页独有展示。
// 这样两页仍保留独有功能，但分页/空状态/容器不再重复。

import type { ReactNode } from "react";
import Pagination from "./Pagination";

export interface AuditEventListProps<T> {
  /** 当前页全部事件（未切片） */
  events: T[];
  /** 当前页码（从 1 开始） */
  currentPage: number;
  /** 每页条数 */
  pageSize: number;
  /** 总条数（默认等于 events.length） */
  total?: number;
  /** 页码变化 */
  onPageChange: (page: number) => void;
  /** 每页条数变化（不传则隐藏选择器） */
  onPageSizeChange?: (size: number) => void;
  /** 单条事件渲染（已切片后的当前页项） */
  renderItem: (item: T) => ReactNode;
  /** 列表外层 className（默认双列网格） */
  gridClassName?: string;
  /** 空状态文案 */
  emptyText?: string;
}

export function AuditEventList<T>({
  events,
  currentPage,
  pageSize,
  total,
  onPageChange,
  onPageSizeChange,
  renderItem,
  gridClassName = "grid gap-3 xl:grid-cols-2",
  emptyText = "当前条件下没有事件",
}: AuditEventListProps<T>) {
  const totalCount = total ?? events.length;
  const totalPages = Math.max(1, Math.ceil(totalCount / pageSize));
  const pageItems = events.slice((currentPage - 1) * pageSize, currentPage * pageSize);

  return (
    <div className="space-y-3 p-4">
      {pageItems.length > 0 ? (
        <div className={gridClassName}>{pageItems.map((item) => renderItem(item) ?? null)}</div>
      ) : null}
      {pageItems.length === 0 && (
        <div className="py-10 text-center text-sm text-slate-500">{emptyText}</div>
      )}
      <Pagination
        currentPage={currentPage}
        totalPages={totalPages}
        pageSize={pageSize}
        total={totalCount}
        onPageChange={onPageChange}
        onPageSizeChange={onPageSizeChange}
      />
    </div>
  );
}
