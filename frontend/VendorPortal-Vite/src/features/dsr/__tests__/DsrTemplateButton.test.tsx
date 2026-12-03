import { DsrTemplateButton } from "@/features/dsr/DsrTemplateButton";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

describe("DsrTemplateButton", () => {
  const originalCreate = URL.createObjectURL;
  const originalRevoke = URL.revokeObjectURL;

  beforeEach(() => {
    vi.stubGlobal("fetch", vi.fn());
    // jsdom implements neither object URLs nor navigation on anchor click.
    URL.createObjectURL = vi.fn(() => "blob:template");
    URL.revokeObjectURL = vi.fn();
  });

  afterEach(() => {
    URL.createObjectURL = originalCreate;
    URL.revokeObjectURL = originalRevoke;
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("downloads the template under its fixed filename", async () => {
    const fetchMock = vi.mocked(fetch);
    fetchMock.mockResolvedValueOnce(new Response("xlsx bytes"));
    const downloads: { href: string; filename: string }[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      downloads.push({ href: this.href, filename: this.download });
    });

    const user = userEvent.setup();
    render(<DsrTemplateButton />);
    await user.click(screen.getByRole("button", { name: /unduh template/i }));

    await waitFor(() =>
      expect(downloads).toEqual([
        { href: "blob:template", filename: "Template_DSR_Universal.xlsx" },
      ]),
    );
    expect(String(fetchMock.mock.calls[0][0])).toContain("/api/v1/dsr/template");
    expect(URL.revokeObjectURL).toHaveBeenCalledWith("blob:template");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("shows a text error when the download fails, and clears it on a successful retry", async () => {
    const fetchMock = vi.mocked(fetch);
    fetchMock
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ error: "internal_error" }), { status: 500 }),
      )
      .mockResolvedValueOnce(new Response("xlsx bytes"));
    const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});

    const user = userEvent.setup();
    render(<DsrTemplateButton />);
    const button = screen.getByRole("button", { name: /unduh template/i });
    await user.click(button);

    expect(await screen.findByRole("alert")).toHaveTextContent(/gagal mengunduh template/i);
    expect(click).not.toHaveBeenCalled();
    expect(button).toBeEnabled();

    await user.click(button);

    await waitFor(() => expect(click).toHaveBeenCalledTimes(1));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });
});
