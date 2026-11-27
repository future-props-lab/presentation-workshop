import {
  LibraryBrowser,
  readLibraryFile,
} from "@shared/ui/LibraryAttachmentPicker";
import { containDialogComposition } from "./dialogKeyboard";
import { useState } from "react";
import { X, Upload } from "lucide-react";
import { useDrawerFocus } from "@shared/ui/useDrawerFocus";
import { uploadImage } from "./api";
import { SvgImport } from "./SvgImport";

export function PresentationImages({
  projectId,
  onClose,
  onChoose,
  onUpload,
  onChooseAttachment,
  initialTab = "文件库",
  initialFile,
  busy = false,
  error = "",
  title = "图片与矢量素材",
  chooseLabel = "插入",
  uploadHint = "选择图片，插入后可裁剪与调整样式",
}: {
  projectId?: string;
  onClose: () => void;
  onChoose: (id: string) => void;
  onUpload?: (file: File) => Promise<void>;
  onChooseAttachment?: (file: File) => Promise<void>;
  initialTab?: string;
  initialFile?: File;
  busy?: boolean;
  error?: string;
  title?: string;
  chooseLabel?: string;
  uploadHint?: string;
}) {
  const root = useDrawerFocus<HTMLDivElement>(onClose, true, false);
  const [tab, setTab] = useState(initialTab);
  return (
    <div
      className="presentation-modal-backdrop"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        onKeyDownCapture={containDialogComposition}
        ref={root}
        className="presentation-dialog presentation-dialog-large presentation-image-library presentation-media-picker"
        role="dialog"
        aria-modal="true"
        aria-label={title === "图片与矢量素材" ? "选择文件库图片" : title}
      >
        <header>
          <h3>{title}</h3>
          <button
            className="icon-btn"
            aria-label="关闭图片选择"
            onClick={onClose}
          >
            <X size={20} />
          </button>
        </header>
        <div
          className="presentation-media-tabs"
          role="tablist"
          aria-label="素材来源"
        >
          {["文件库", "上传图片", "SVG"].map((value) => (
            <button
              key={value}
              role="tab"
              aria-selected={value === tab}
              onClick={() => setTab(value)}
            >
              {value === "文件库" ? "浏览素材" : value}
            </button>
          ))}
        </div>
        {error && <p role="alert">{error}</p>}
        {tab === "文件库" ? (
          <LibraryBrowser
            picker
            projectId={projectId}
            accept="image/*"
            disabled={busy}
            onSelect={async (items, signal) => {
              const item = items[0];
              if (!item) return;
              if (item.source === "core") {
                const upload = onChooseAttachment || onUpload;
                const file = await readLibraryFile(item, signal);
                signal.throwIfAborted();
                if (upload) await upload(file);
                else {
                  const asset = await uploadImage(file);
                  signal.throwIfAborted();
                  onChoose(asset.id);
                }
              } else {
                signal.throwIfAborted();
                onChoose(item.id);
              }
            }}
          />
        ) : tab === "SVG" ? (
          <SvgImport
            initialFile={initialFile}
            busy={busy}
            onConfirm={async (file) => {
              await onUpload?.(file);
            }}
          />
        ) : (
          <div className="presentation-upload-zone presentation-dialog-body">
            <Upload size={32} />
            <p>{uploadHint}</p>
            {initialFile && (
              <button
                className="btn primary"
                disabled={busy}
                onClick={() => void onUpload?.(initialFile)}
              >
                插入{initialFile.name || "图片"}
              </button>
            )}
            <label className="btn presentation-file-input">
              选择图片
              <input
                type="file"
                accept="image/png,image/jpeg,image/webp,image/gif,image/avif"
                disabled={busy}
                onChange={(e) => {
                  const file = e.target.files?.[0];
                  if (file) void onUpload?.(file);
                }}
              />
            </label>
          </div>
        )}
      </div>
    </div>
  );
}
