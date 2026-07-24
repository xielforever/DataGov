import { describe, it, expect } from "vitest";
import { hasPermission } from "@/utils/permissions";

describe("hasPermission", () => {
  it("returns true when no permission is required", () => {
    expect(hasPermission(["any"], undefined)).toBe(true);
    expect(hasPermission(["any"], [])).toBe(true);
    expect(hasPermission(undefined, undefined)).toBe(true);
  });

  it("returns true when user has the exact required permission", () => {
    expect(hasPermission(["asset:read"], "asset:read")).toBe(true);
  });

  it("returns false when user lacks the required permission", () => {
    expect(hasPermission(["asset:read"], "asset:write")).toBe(false);
  });

  it("returns true when user has platform wildcard", () => {
    expect(hasPermission(["platform:*"], "asset:write")).toBe(true);
  });

  it("matches wildcard scoped permissions", () => {
    expect(hasPermission(["asset:*"], "asset:read")).toBe(true);
    expect(hasPermission(["asset:*"], "data:read")).toBe(false);
  });

  it("handles multiple required permissions (OR logic)", () => {
    expect(hasPermission(["asset:read"], ["asset:read", "asset:write"])).toBe(
      true,
    );
    expect(hasPermission(["data:read"], ["asset:read", "asset:write"])).toBe(
      false,
    );
  });

  it("handles undefined user permissions gracefully", () => {
    expect(hasPermission(undefined, "asset:read")).toBe(false);
  });
});
