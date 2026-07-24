import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import Breadcrumb from "@/components/common/Breadcrumb";

describe("Breadcrumb", () => {
  it("renders all item labels", () => {
    render(<Breadcrumb items={[{ label: "首页" }, { label: "设置" }]} />);
    expect(screen.getByText("首页")).toBeInTheDocument();
    expect(screen.getByText("设置")).toBeInTheDocument();
  });

  it("marks the last item with cyan text", () => {
    const { container } = render(
      <Breadcrumb items={[{ label: "A" }, { label: "B" }]} />,
    );
    const spans = container.querySelectorAll("span");
    const lastSpan = spans[spans.length - 1];
    expect(lastSpan.className).toContain("text-cyan-400");
  });

  it("renders separator SVGs between items", () => {
    const { container } = render(
      <Breadcrumb items={[{ label: "X" }, { label: "Y" }, { label: "Z" }]} />,
    );
    const svgs = container.querySelectorAll("svg");
    // 3 items → 2 separators
    expect(svgs.length).toBe(2);
  });
});
