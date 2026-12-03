import { useToastStore } from "@/lib/hooks/useToast";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createVendorUser, getVendorUserOptions, updateVendorUser } from "../api";
import { VendorUserForm } from "../components/VendorUserForm";
import type { VendorUser, VendorUserOptions } from "../types";
import { OPTIONS, vendorUser } from "./fixtures";

vi.mock("../api", () => ({
  createVendorUser: vi.fn(),
  getVendorUserOptions: vi.fn(),
  updateVendorUser: vi.fn(),
}));

const create = vi.mocked(createVendorUser);
const getOptions = vi.mocked(getVendorUserOptions);
const update = vi.mocked(updateVendorUser);

function renderForm(user: VendorUser | null = null, options: VendorUserOptions = OPTIONS) {
  const handlers = { onCreated: vi.fn(), onUpdated: vi.fn(), onCancel: vi.fn() };
  render(
    <QueryClientProvider client={new QueryClient()}>
      <VendorUserForm user={user} options={options} {...handlers} />
    </QueryClientProvider>,
  );
  return { ...handlers, user: userEvent.setup() };
}

const field = (name: RegExp) => screen.getByLabelText(name);
const submit = () => screen.getByRole("button", { name: /Daftarkan|Simpan/ });
const radio = (name: string) => screen.getByRole("radio", { name });
const checkbox = (name: RegExp) => screen.getByRole("checkbox", { name });

async function fillRequired(user: ReturnType<typeof userEvent.setup>) {
  await user.type(field(/^Nama Pengguna/), "budi");
  await user.type(field(/^Nama lengkap/), "Budi Santoso");
  await user.type(field(/^Email/), "budi@vendor.test");
  await user.selectOptions(field(/^Vendor/), "1");
  await user.selectOptions(field(/^Role/), "VENDOR-USER");
}

beforeEach(() => {
  create.mockReset();
  getOptions.mockReset();
  getOptions.mockResolvedValue(OPTIONS);
  update.mockReset();
  useToastStore.setState({ toasts: [] });
});

describe("VendorUserForm — validation (Req 3.1, 3.7)", () => {
  it("lists every missing field in a focused summary and sends nothing", async () => {
    const { user } = renderForm();

    await user.click(submit());

    const summary = await screen.findByRole("alert");
    expect(summary).toHaveTextContent("Periksa 5 isian berikut");
    await waitFor(() => expect(summary).toHaveFocus());
    expect(field(/^Email/)).toHaveAttribute("aria-invalid", "true");
    expect(field(/^Email/)).toHaveAccessibleDescription("Wajib diisi");
    expect(create).not.toHaveBeenCalled();
  });

  it("rejects a malformed email on blur", async () => {
    const { user } = renderForm();

    await user.type(field(/^Email/), "bukan-email");
    await user.tab();

    expect(await screen.findByText("Format email tidak valid")).toBeInTheDocument();
  });

  it("requires at least one vault in 'selected' mode", async () => {
    const { user } = renderForm();
    await fillRequired(user);
    await user.selectOptions(field(/^Cabang/), "10");
    await user.click(radio("Pilih vault tertentu"));

    await user.click(submit());

    expect(await screen.findByRole("alert")).toHaveTextContent("Pilih minimal satu vault");
    expect(create).not.toHaveBeenCalled();
  });
});

describe("VendorUserForm — branch and vault scope (Req 3.2, 4.2)", () => {
  it("offers only the chosen vendor's branches and the chosen branch's vaults", async () => {
    const { user } = renderForm();
    expect(field(/^Cabang/)).toBeDisabled();

    await user.selectOptions(field(/^Vendor/), "1");
    expect(screen.queryByRole("option", { name: "Surabaya (SBY)" })).not.toBeInTheDocument();

    await user.selectOptions(field(/^Cabang/), "10");
    await user.click(radio("Pilih vault tertentu"));
    expect(screen.getAllByRole("checkbox")).toHaveLength(2);
    expect(screen.queryByRole("checkbox", { name: /Vault Jakarta/ })).not.toBeInTheDocument();
  });

  it("resets the vault selection with a note when the branch changes", async () => {
    const { user } = renderForm();
    await fillRequired(user);
    await user.selectOptions(field(/^Cabang/), "10");
    await user.click(radio("Pilih vault tertentu"));
    await user.click(checkbox(/Vault Medan 1/));
    expect(screen.getByText("1 vault dipilih")).toBeInTheDocument();

    await user.selectOptions(field(/^Cabang/), "11");

    expect(screen.getByText("Pilihan vault direset karena cabang berubah.")).toBeInTheDocument();
    expect(screen.getByText("0 vault dipilih")).toBeInTheDocument();
    expect(checkbox(/Vault Jakarta 1/)).not.toBeChecked();
  });

  it("clears the branch when the vendor changes", async () => {
    const { user } = renderForm();
    await user.selectOptions(field(/^Vendor/), "1");
    await user.selectOptions(field(/^Cabang/), "10");

    await user.selectOptions(field(/^Vendor/), "2");

    expect(field(/^Cabang/)).toHaveValue("");
  });

  it("without a branch covers all vendor vaults and sends branch_all with no vault ids", async () => {
    create.mockResolvedValue({ user: vendorUser(), temporary_password: "x" });
    const { user, onCreated } = renderForm();
    await fillRequired(user);
    await user.selectOptions(field(/^Cabang/), "10");
    await user.click(radio("Pilih vault tertentu"));
    await user.click(checkbox(/Vault Medan 1/));
    await user.selectOptions(field(/^Cabang/), "");

    expect(screen.getByText(/user mengurus semua vault vendor/)).toBeInTheDocument();
    expect(screen.queryByRole("radio")).not.toBeInTheDocument();
    await user.click(submit());

    await waitFor(() => expect(onCreated).toHaveBeenCalled());
    expect(create.mock.calls[0]?.[0]).toMatchObject({
      vendor_id: 1,
      vendor_branch_id: null,
      vault_mode: "branch_all",
      vault_ids: [],
    });
  });

  it("shows a search box only above 8 vaults and filters by name or code", async () => {
    const vaults = Array.from({ length: 9 }, (_, i) => ({
      id: 200 + i,
      vendor_branch_id: 10,
      vault_code: `C-${i}`,
      vault_name: `Vault ${i}`,
    }));
    const { user } = renderForm(null, { ...OPTIONS, vaults });
    await user.selectOptions(field(/^Vendor/), "1");
    await user.selectOptions(field(/^Cabang/), "10");
    await user.click(radio("Pilih vault tertentu"));

    await user.type(screen.getByRole("searchbox", { name: "Cari vault" }), "c-3");
    expect(screen.getAllByRole("checkbox")).toHaveLength(1);

    await user.type(screen.getByRole("searchbox", { name: "Cari vault" }), "zzz");
    expect(screen.getByText("Tidak ada vault yang cocok.")).toBeInTheDocument();
  });
});

describe("VendorUserForm — submit and server errors (Req 3.4, 4.3, 4.4)", () => {
  it("creates with the selected vaults and hands back the temporary password", async () => {
    const created = { user: vendorUser(), temporary_password: "Abcd1234Efgh5678" };
    create.mockResolvedValue(created);
    const { user, onCreated } = renderForm();
    await fillRequired(user);
    await user.selectOptions(field(/^Cabang/), "10");
    await user.click(radio("Pilih vault tertentu"));
    await user.click(checkbox(/Vault Medan 2/));

    await user.click(submit());

    await waitFor(() => expect(onCreated).toHaveBeenCalledWith(created));
    expect(create.mock.calls[0]?.[0]).toMatchObject({
      username: "budi",
      vendor_branch_id: 10,
      vault_mode: "selected",
      vault_ids: [101],
    });
  });

  it("keeps Vendor and username read-only on edit and updates the user", async () => {
    update.mockResolvedValue(vendorUser());
    const { user, onUpdated } = renderForm(vendorUser());

    expect(field(/^Nama Pengguna/)).toHaveAttribute("readonly");
    expect(field(/^Vendor/)).toHaveAttribute("readonly");
    expect(field(/^Vendor/)).toHaveValue("PT Gardanet");
    expect(checkbox(/Vault Medan 1/)).toBeChecked();
    await user.click(submit());

    await waitFor(() => expect(onUpdated).toHaveBeenCalled());
    expect(update).toHaveBeenCalledWith(
      5,
      expect.objectContaining({ vendor_branch_id: 10, vault_ids: [100] }),
    );
  });

  it.each([
    [
      "422 details",
      {
        status: 422,
        message: "Validasi gagal",
        details: [{ field: "vault_ids", message: "Vault bukan milik cabang" }],
      },
      "Vault bukan milik cabang",
    ],
    ["409 conflict", { status: 409, message: "email: sudah dipakai" }, "sudah dipakai"],
  ])("maps a %s onto its field", async (_name, error, message) => {
    create.mockRejectedValue(error);
    const { user, onCreated } = renderForm();
    await fillRequired(user);

    await user.click(submit());

    // The summary repeats the message that also sits next to the field.
    expect(await screen.findByRole("alert")).toHaveTextContent(message);
    expect(screen.getAllByText(new RegExp(message)).length).toBeGreaterThan(0);
    expect(onCreated).not.toHaveBeenCalled();
  });

  it("toasts a non-field server error", async () => {
    create.mockRejectedValue({ status: 500, message: "Terjadi kesalahan internal" });
    const { user, onCreated } = renderForm();
    await fillRequired(user);

    await user.click(submit());

    await waitFor(() =>
      expect(useToastStore.getState().toasts[0]).toMatchObject({
        type: "error",
        message: "Terjadi kesalahan internal",
      }),
    );
    expect(onCreated).not.toHaveBeenCalled();
  });
});
