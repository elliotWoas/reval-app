import { describe, expect, it } from "vitest";
import { fa } from "./fa";
import { en } from "./en";

describe("translations", () => {
  it("have the same keys and placeholders in every language", () => {
    expect(Object.keys(en).sort()).toEqual(Object.keys(fa).sort());
    const vars = (s: string) => (s.match(/\{\w+\}/g) ?? []).sort();
    for (const k of Object.keys(fa) as (keyof typeof fa)[]) expect(vars(en[k]), k).toEqual(vars(fa[k]));
  });
});
