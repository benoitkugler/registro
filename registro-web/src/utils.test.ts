import { expect, test } from "bun:test";
import { Camps, FormRules } from "./utils";
import type { Date_, Int } from "./clients/backoffice/logic/api";

function campWithStart(dateDebut: string) {
  return {
    Nom: "Camp test",
    DateDebut: dateDebut as Date_,
    Duree: 1 as Int,
  };
}

test("quotient familial grid", () => {
  const defaultGrid = Camps.defaultQuotientFamilial();
  expect(Camps.isQuotientFamilialActive([])).toBe(false);
  expect(Camps.isQuotientFamilialActive(null)).toBe(false);
  expect(Camps.isQuotientFamilialActive(defaultGrid)).toBe(true);
  expect(defaultGrid[defaultGrid.length - 1].Pourcentage as number).toBe(100);
});

test("mail list validator", () => {
  const func = FormRules.validMails();
  expect(func(["ok@free.fr"])).toBe(true);
  expect(func(["notok@free.fr notok@free.fr"])).not.toBe(true);
  expect(func(["l.xxxxx@bluewin.ch so.xxxxx@bluewin.ch"])).not.toBe(true);
});

test("camp starts before a given number of days", () => {
  const now = new Date("2026-11-28T12:00:00Z");
  expect(Camps.startBefore(campWithStart("2026-12-01"), 7, now)).toBe(true);
  expect(Camps.startBefore(campWithStart("2026-12-10"), 7, now)).toBe(false);
  expect(Camps.startBefore(campWithStart("2026-11-20"), 7, now)).toBe(true);
  expect(Camps.startBefore(campWithStart("1901-01-01"), 7, now)).toBe(false);
});
