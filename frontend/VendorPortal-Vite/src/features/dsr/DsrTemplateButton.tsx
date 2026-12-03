import { Button } from "@/components/ui/Button";
import { downloadDsrTemplate } from "@/features/dsr/dsrUploadApi";
import { AlertTriangle, Download } from "lucide-react";
import { useState } from "react";

/** Downloads the universal DSR template (the endpoint needs the auth header). */
export function DsrTemplateButton() {
  const [isLoading, setIsLoading] = useState(false);
  const [hasError, setHasError] = useState(false);

  const handleClick = async () => {
    setIsLoading(true);
    setHasError(false);
    try {
      await downloadDsrTemplate();
    } catch {
      setHasError(true);
    } finally {
      setIsLoading(false);
    }
  };

  return (
    <div className="flex flex-col items-center gap-2">
      <Button
        type="button"
        variant="secondary"
        isLoading={isLoading}
        onClick={() => void handleClick()}
      >
        {!isLoading && <Download className="size-4" aria-hidden="true" />}
        Unduh template
      </Button>
      {hasError && (
        <p role="alert" className="flex items-center gap-1 text-sm text-danger-fg">
          <AlertTriangle className="size-4 shrink-0" aria-hidden="true" />
          Gagal mengunduh template. Silakan coba lagi.
        </p>
      )}
    </div>
  );
}
