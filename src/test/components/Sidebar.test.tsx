import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import Sidebar from "@/components/layout/Sidebar";

vi.mock("@/navigation/registry", () => ({
  menuItems: [
    {
      id: "dashboard",
      label: "仪表盘",
      icon: "📊",
      children: undefined,
    },
    {
      id: "asset",
      label: "数据资产",
      icon: "📂",
      children: [
        { id: "asset-overview", label: "资产概览" },
        { id: "asset-register", label: "资产注册" },
      ],
    },
  ],
}));

vi.mock("@/utils/permissions", () => ({
  hasPermission: () => true,
}));

describe("Sidebar", () => {
  it("renders menu item labels when not collapsed", () => {
    render(
      <Sidebar
        collapsed={false}
        onToggle={() => {}}
        activeMenu="dashboard"
        onMenuSelect={() => {}}
      />,
    );
    expect(screen.getByText("仪表盘")).toBeInTheDocument();
    expect(screen.getByText("数据资产")).toBeInTheDocument();
  });

  it("hides labels when collapsed", () => {
    render(
      <Sidebar
        collapsed={true}
        onToggle={() => {}}
        activeMenu="dashboard"
        onMenuSelect={() => {}}
      />,
    );
    // Labels should not be visible in collapsed mode
    expect(screen.queryByText("仪表盘")).not.toBeInTheDocument();
    expect(screen.queryByText("数据资产")).not.toBeInTheDocument();
  });

  it("calls onMenuSelect when clicking a leaf menu item", () => {
    const onMenuSelect = vi.fn();
    render(
      <Sidebar
        collapsed={false}
        onToggle={() => {}}
        activeMenu="dashboard"
        onMenuSelect={onMenuSelect}
      />,
    );
    fireEvent.click(screen.getByText("仪表盘"));
    expect(onMenuSelect).toHaveBeenCalledWith("dashboard");
  });

  it("expands children when clicking a parent menu item", () => {
    render(
      <Sidebar
        collapsed={false}
        onToggle={() => {}}
        activeMenu="dashboard"
        onMenuSelect={() => {}}
      />,
    );
    // Click "数据资产" to expand submenu
    fireEvent.click(screen.getByText("数据资产"));
    expect(screen.getByText("资产概览")).toBeInTheDocument();
    expect(screen.getByText("资产注册")).toBeInTheDocument();
  });
});
