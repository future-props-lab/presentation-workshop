// @vitest-environment jsdom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it } from "vitest";
import type { TransferProgress } from "@fpl/transfer";
import { useTransferProgress } from "@fpl/transfer/react";

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

it("ignores stale progress and completion after overlap or unmount", async () => {
  let state!: ReturnType<typeof useTransferProgress>;
  function Meter() {
    state = useTransferProgress();
    return null;
  }
  const root = createRoot(document.createElement("div"));
  await act(async () => root.render(<Meter />));
  function operation() {
    let report!: (event: TransferProgress) => void;
    let finish!: () => void;
    let done!: Promise<void>;
    act(() => {
      done = state.run((progress) => {
        report = progress;
        return new Promise<void>((resolve) => {
          finish = resolve;
        });
      });
    });
    return {
      progress: (loaded: number) =>
        act(() =>
          report({
            direction: "download",
            phase: "transferring",
            loaded,
            bytesPerSecond: 0,
          }),
        ),
      finish: async () =>
        act(async () => {
          finish();
          await done;
        }),
    };
  }
  const first = operation();
  const second = operation();
  second.progress(10);
  first.progress(100);
  await first.finish();
  expect(state.progress?.loaded).toBe(10);
  await second.finish();
  expect(state.progress).toBeUndefined();
  const last = operation();
  await act(async () => root.unmount());
  last.progress(20);
  await last.finish();
  expect(state.progress).toBeUndefined();
});
