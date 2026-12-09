import { describe, expect, it } from "vitest";
import {
  availableProfileTabs,
  isProfileTabAvailable,
} from "@/features/profile/model/profile-tabs";

describe("profile tabs", () => {
  it("hides owner-only tabs from visitors", () => {
    expect(availableProfileTabs(false)).toEqual(["about", "badges"]);
    expect(isProfileTabAvailable("purchases", false)).toBe(false);
    expect(isProfileTabAvailable("certificates", false)).toBe(false);
  });

  it("offers every tab to the owner", () => {
    expect(availableProfileTabs(true)).toHaveLength(4);
    expect(isProfileTabAvailable("purchases", true)).toBe(true);
  });
});
