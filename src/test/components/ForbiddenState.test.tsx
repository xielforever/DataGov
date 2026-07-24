import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import ForbiddenState from "@/components/common/ForbiddenState";

describe("ForbiddenState", () => {
  it("renders default title and description", () => {
    render(<ForbiddenState />);
    expect(screen.getByText("无权访问当前能力")).toBeInTheDocument();
    expect(screen.getByText(/你的账号暂未开通/)).toBeInTheDocument();
  });

  it("renders custom title and description", () => {
    render(<ForbiddenState title="禁止操作" description="请联系管理员" />);
    expect(screen.getByText("禁止操作")).toBeInTheDocument();
    expect(screen.getByText("请联系管理员")).toBeInTheDocument();
  });

  it("renders required permission tags", () => {
    render(
      <ForbiddenState requiredPermissions={["asset:read", "asset:write"]} />,
    );
    expect(screen.getByText("asset:read")).toBeInTheDocument();
    expect(screen.getByText("asset:write")).toBeInTheDocument();
  });
});
