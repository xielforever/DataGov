import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import Pagination from "@/components/common/Pagination";

describe("Pagination", () => {
  it("returns null when totalPages <= 1", () => {
    const { container } = render(
      <Pagination
        currentPage={1}
        totalPages={1}
        pageSize={10}
        total={5}
        onPageChange={() => {}}
      />,
    );
    expect(container.firstChild).toBeNull();
  });

  it("renders page number buttons when totalPages > 1", () => {
    render(
      <Pagination
        currentPage={1}
        totalPages={3}
        pageSize={10}
        total={25}
        onPageChange={() => {}}
      />,
    );
    expect(screen.getByText("1")).toBeInTheDocument();
    expect(screen.getByText("2")).toBeInTheDocument();
    expect(screen.getByText("3")).toBeInTheDocument();
  });

  it("calls onPageChange when clicking next button", () => {
    const onPageChange = vi.fn();
    render(
      <Pagination
        currentPage={1}
        totalPages={3}
        pageSize={10}
        total={25}
        onPageChange={onPageChange}
      />,
    );
    // ChevronRight button — second-to-last button
    const buttons = screen.getAllByRole("button");
    const nextBtn = buttons[buttons.length - 2];
    fireEvent.click(nextBtn);
    expect(onPageChange).toHaveBeenCalledWith(2);
  });

  it("disables first-page button when on page 1", () => {
    render(
      <Pagination
        currentPage={1}
        totalPages={3}
        pageSize={10}
        total={25}
        onPageChange={() => {}}
      />,
    );
    const buttons = screen.getAllByRole("button");
    // First button — ChevronsLeft (first page)
    expect(buttons[0]).toBeDisabled();
    // Second button — ChevronLeft (previous page)
    expect(buttons[1]).toBeDisabled();
  });
});
