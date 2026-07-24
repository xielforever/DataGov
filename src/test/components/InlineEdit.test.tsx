import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import InlineEdit from "@/components/common/InlineEdit";

describe("InlineEdit", () => {
  it("renders in view mode with value", () => {
    render(<InlineEdit value="测试名称" onSave={() => {}} />);
    expect(screen.getByText("测试名称")).toBeInTheDocument();
  });

  it("renders placeholder when value is empty", () => {
    render(<InlineEdit value="" onSave={() => {}} />);
    expect(screen.getByText("点击编辑")).toBeInTheDocument();
  });

  it("switches to edit mode on click", () => {
    render(<InlineEdit value="编辑我" onSave={() => {}} />);
    fireEvent.click(screen.getByText("编辑我"));
    const input = screen.getByDisplayValue("编辑我");
    expect(input).toBeInTheDocument();
  });

  it("calls onSave on blur with trimmed value", () => {
    const onSave = vi.fn();
    render(<InlineEdit value="hello" onSave={onSave} />);
    fireEvent.click(screen.getByText("hello"));
    const input = screen.getByDisplayValue("hello");
    fireEvent.change(input, { target: { value: "world" } });
    fireEvent.blur(input);
    expect(onSave).toHaveBeenCalledWith("world");
  });

  it("does not show pencil icon when showIcon is false", () => {
    const { container } = render(
      <InlineEdit value="test" onSave={() => {}} showIcon={false} />,
    );
    const pencil = container.querySelector("svg.lucide-pencil");
    expect(pencil).not.toBeInTheDocument();
  });
});
