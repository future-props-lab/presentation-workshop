import {
  ProductFilePicker,
  readLibraryFile,
} from "@shared/ui/LibraryAttachmentPicker";
import { useTransferProgress } from "@platform/api/useTransferProgress";
import { TransferFeedback } from "@shared/ui/TransferFeedback";
import { LoadingState } from "@shared/ui/LoadingState";
import { useEffect, useRef, useState } from "react";
import { uploadImage } from "../api";

export function MediaChooser({
  kind,
  value,
  change,
  label,
}: {
  kind: "image" | "audio" | "video";
  value: string | null;
  change: (id: string) => void;
  label: string;
}) {
  const { run: runTransfer, progress: activeTransferProgress } =
    useTransferProgress();

  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const [selection, setSelection] = useState<{ id: string; label: string }>();
  const [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  return (
    <div className="presentation-object-media">
      <TransferFeedback progress={activeTransferProgress} />

      <ProductFilePicker
        key={`${kind}:${value}`}
        label={value ? `更换${label}` : `选择${label}`}
        accept={`${kind}/*`}
        disabled={busy}
        onSelect={async (items, signal) => {
          const item = items[0];
          if (!item) return;
          let id = item.id;
          if (item.source === "core") {
            const file = await readLibraryFile(item, signal);
            const asset = await runTransfer((onProgress) =>
              uploadImage(file, { onProgress }),
            );
            id = asset.id;
          }
          signal.throwIfAborted();
          if (!mounted.current) return;
          change(id);
          setSelection({ id, label: item.name });
        }}
      />
      <label className="btn presentation-object-upload">
        {busy ? (
          <LoadingState variant="inline" label="上传中…" />
        ) : (
          `上传${label}`
        )}
        <input
          aria-label={`上传${label}`}
          type="file"
          hidden
          disabled={busy}
          accept={`${kind}/*`}
          onChange={(event) => {
            const file = event.target.files?.[0];
            event.target.value = "";
            if (!file) return;
            setBusy(true);
            setError("");
            void runTransfer((onProgress) => uploadImage(file, { onProgress }))
              .then((asset) => {
                if (!mounted.current) return;
                change(asset.id);
                setSelection({ id: asset.id, label: asset.display_name });
              })
              .catch((e) => {
                if (mounted.current)
                  setError(e instanceof Error ? e.message : "上传失败");
              })
              .finally(() => {
                if (mounted.current) setBusy(false);
              });
          }}
        />
      </label>
      {error && <p role="alert">{error}</p>}
    </div>
  );
}
