import { describe, expect, it } from "vitest";
import { addDays, dayLabel, dayOfMonth, monthDays, monthStart, shiftMonth, weekStart, weekday } from "./dates";

describe("dates", () => {
  it("does day arithmetic without timezone drift", () => {
    expect(addDays("2026-03-20", 1)).toBe("2026-03-21");
    expect(addDays("2026-01-01", -1)).toBe("2025-12-31");
    expect(weekday("2026-11-21")).toBe(6); // Saturday
  });

  it("uses the Saturday team week, like the Go backend", () => {
    expect(weekStart("2026-11-21")).toBe("2026-11-21");
    expect(weekStart("2026-11-24")).toBe("2026-11-21");
    expect(weekStart("2026-11-27")).toBe("2026-11-21");
  });

  it("builds Jalali months for Persian", () => {
    // 1 Azar 1405 = 22 Nov 2026; Azar has 30 days
    expect(monthStart("2026-11-24", "fa")).toBe("2026-11-22");
    expect(dayOfMonth("2026-11-22", "fa")).toBe(1);
    const azar = monthDays("2026-11-24", "fa");
    expect(azar).toHaveLength(30);
    expect(azar[0]).toBe("2026-11-22");
    expect(shiftMonth("2026-11-24", "fa", 1)).toBe("2026-12-22");
    expect(shiftMonth("2026-11-24", "fa", -1)).toBe("2026-10-23");
  });

  it("builds Gregorian months for English", () => {
    expect(monthDays("2026-02-10", "en")).toHaveLength(28);
    expect(monthStart("2026-11-24", "en")).toBe("2026-11-01");
  });

  it("keeps Persian date parts in reading order", () => {
    const s = dayLabel("2026-11-24", "fa", { weekday: true });
    expect(s.startsWith("سه‌شنبه")).toBe(true);
    expect(s).not.toContain(",");
  });
});
