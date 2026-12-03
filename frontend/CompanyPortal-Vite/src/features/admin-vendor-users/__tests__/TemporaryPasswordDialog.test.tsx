import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { TemporaryPasswordDialog } from "../components/TemporaryPasswordDialog";

const PASSWORD = "Abcd1234Efgh5678";

function renderDialog() {
  const onClose = vi.fn();
  const user = userEvent.setup(); // installs the clipboard stub
  render(<TemporaryPasswordDialog username="budi" password={PASSWORD} onClose={onClose} />);
  return { user, onClose };
}

describe("TemporaryPasswordDialog (Req 3.4)", () => {
  it("shows the whole password once, with the one-time warning", () => {
    renderDialog();

    const dialog = screen.getByRole("dialog", { name: "Password sementara" });
    expect(dialog.querySelector("code")?.textContent).toBe(PASSWORD);
    expect(dialog).toHaveTextContent("hanya ditampilkan sekali");
  });

  it("ignores Escape and overlay clicks; only its own button closes it", async () => {
    const { user, onClose } = renderDialog();

    expect(screen.queryByRole("button", { name: /Tutup/ })).not.toBeInTheDocument();
    await user.keyboard("{Escape}");
    const overlay = screen.getByRole("dialog").previousElementSibling as HTMLElement;
    await user.click(overlay);
    expect(onClose).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Saya sudah menyimpan password" }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("copies the password and announces it", async () => {
    const { user } = renderDialog();

    await user.click(screen.getByRole("button", { name: "Salin" }));

    expect(await screen.findByText("Password tersalin")).toBeInTheDocument();
    expect(await navigator.clipboard.readText()).toBe(PASSWORD);
  });

  it("tells the user to copy manually when the clipboard fails", async () => {
    const { user } = renderDialog();
    vi.spyOn(navigator.clipboard, "writeText").mockRejectedValue(new Error("denied"));

    await user.click(screen.getByRole("button", { name: "Salin" }));

    expect(await screen.findByText(/Gagal menyalin/)).toBeInTheDocument();
  });
});
