// periodic.autodone.test.tsx — the auto-done checkbox on each PERIODIC row
// and on the add form: what it shows, and which op a click sends.

import { render, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("../../api/client.ts", async (importOriginal) => {
  const orig = (await importOriginal()) as Record<string, unknown>;
  return {
    ...orig,
    fetchPeriodic: vi.fn(),
    addPeriodic: vi.fn(),
    periodicOp: vi.fn(),
    runPeriodic: vi.fn(),
  };
});

import * as client from "../../api/client.ts";
import type { WebPeriodic } from "../../api/types.ts";
import { PeriodicView } from "./PeriodicView.tsx";

const autoFetch = vi.mocked(client.fetchPeriodic);
const autoAdd = vi.mocked(client.addPeriodic);
const autoOp = vi.mocked(client.periodicOp);

const autoRow = (over: Partial<WebPeriodic>): WebPeriodic => ({
  name: "triage",
  prefix: "triage",
  at: "09:00",
  days: [],
  every: "",
  cadence: "daily 09:00",
  enabled: true,
  auto_done: false,
  builtin: false,
  template: "---\nrepo: kraken\n---\nbody\n",
  last_date: "",
  last_slug: "",
  last_note: "",
  last_at: 0,
  next_due: 0,
  created_at: 1,
  ...over,
});

const autoDream = autoRow({ name: "dream", prefix: "dream", builtin: true, template: "", auto_done: true });

const autoBox = (name: string) => {
  const el = document.querySelector(
    `[data-periodic="${CSS.escape(name)}"] input[name="auto_done"]`,
  );
  if (!(el instanceof HTMLInputElement)) throw new Error(`no auto-done checkbox on ${name}`);
  return el;
};

async function autoRender() {
  const onToast = vi.fn();
  render(<PeriodicView active onToast={onToast} />);
  await waitFor(() => expect(document.querySelector('[data-periodic="triage"]')).toBeTruthy());
  return onToast;
}

describe("PeriodicView auto-done", () => {
  beforeEach(() => {
    autoFetch.mockReset();
    autoAdd.mockReset();
    autoOp.mockReset();
    autoFetch.mockResolvedValue({ periodic: [autoDream, autoRow({})] });
    autoAdd.mockResolvedValue({ ok: true });
    autoOp.mockResolvedValue({ ok: true });
  });

  it("shows each row's setting, the dream row included", async () => {
    await autoRender();
    expect(autoBox("dream").checked).toBe(true);
    expect(autoBox("triage").checked).toBe(false);
  });

  it("turns it on for a row that has it off, and refetches", async () => {
    await autoRender();
    const before = autoFetch.mock.calls.length;
    await userEvent.click(autoBox("triage"));
    await waitFor(() => expect(autoOp).toHaveBeenCalledWith("auto-done-on", "triage"));
    await waitFor(() => expect(autoFetch.mock.calls.length).toBeGreaterThan(before));
  });

  it("turns it off for a row that has it on", async () => {
    await autoRender();
    await userEvent.click(autoBox("dream"));
    await waitFor(() => expect(autoOp).toHaveBeenCalledWith("auto-done-off", "dream"));
  });

  it("toasts the server's refusal", async () => {
    autoOp.mockRejectedValue(new Error("no periodic job named triage"));
    const onToast = await autoRender();
    await userEvent.click(autoBox("triage"));
    await waitFor(() => expect(onToast).toHaveBeenCalled());
    expect(String(onToast.mock.calls[0]![0])).toContain("no periodic job named triage");
  });

  const fillForm = async () => {
    const form = document.querySelector("form#periodic-add")!;
    const input = (name: string) => form.querySelector(`[name="${name}"]`) as HTMLInputElement;
    await userEvent.type(input("name"), " nightly ");
    await userEvent.type(input("prefix"), "nightly");
    await userEvent.type(input("at"), "07:00");
    await userEvent.type(input("template"), "body");
    return { form, input };
  };

  it("an add with the box ticked sends auto-done-on for the new row, then clears the box", async () => {
    await autoRender();
    const { form, input } = await fillForm();
    await userEvent.click(input("auto_done"));
    await userEvent.click(form.querySelector('button[type="submit"]')!);
    await waitFor(() => expect(autoAdd).toHaveBeenCalledTimes(1));
    // the add body is the row's strings only: the server refuses unknown keys
    expect(Object.keys(autoAdd.mock.calls[0]![0]).sort()).toEqual(
      ["at", "days", "every", "name", "prefix", "template"],
    );
    await waitFor(() => expect(autoOp).toHaveBeenCalledWith("auto-done-on", "nightly"));
    await waitFor(() => expect(input("auto_done").checked).toBe(false));
  });

  it("an add with the box clear sends no setting op", async () => {
    await autoRender();
    const { form } = await fillForm();
    await userEvent.click(form.querySelector('button[type="submit"]')!);
    await waitFor(() => expect(autoAdd).toHaveBeenCalledTimes(1));
    expect(autoOp).not.toHaveBeenCalled();
  });
});
