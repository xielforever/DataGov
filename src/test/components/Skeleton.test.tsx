import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import {
  Skeleton,
  CardSkeleton,
  TableSkeleton,
} from "@/components/common/Skeleton";

describe("Skeleton", () => {
  it("renders with default classes", () => {
    const { container } = render(<Skeleton />);
    const div = container.firstChild as HTMLElement;
    expect(div).toHaveClass("animate-pulse");
    expect(div).toHaveClass("bg-slate-700/50");
    expect(div).toHaveClass("rounded");
  });

  it("accepts additional className", () => {
    const { container } = render(<Skeleton className="h-5 w-2/3" />);
    const div = container.firstChild as HTMLElement;
    expect(div).toHaveClass("h-5");
    expect(div).toHaveClass("w-2/3");
  });
});

describe("CardSkeleton", () => {
  it("renders a card with skeleton children", () => {
    const { container } = render(<CardSkeleton />);
    expect(container.firstChild).toHaveClass("bg-slate-800/40");
    // Should contain multiple skeleton elements
    const skeletons = container.querySelectorAll(".animate-pulse");
    expect(skeletons.length).toBeGreaterThanOrEqual(4);
  });
});

describe("TableSkeleton", () => {
  it("renders with default 5 rows and 5 cols", () => {
    const { container } = render(<TableSkeleton />);
    const rows = container.querySelectorAll(".border-b");
    // header row + 5 data rows = 6 border-b elements
    expect(rows.length).toBe(6);
  });

  it("accepts custom row and col count", () => {
    const { container } = render(<TableSkeleton rows={2} cols={3} />);
    const rows = container.querySelectorAll(".border-b");
    // header row + 2 data rows = 3 border-b elements
    expect(rows.length).toBe(3);
  });
});
