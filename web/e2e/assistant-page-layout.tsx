import { createRoot } from "react-dom/client";
import { createAssistantPageLayout } from "@fpl/assistant-runtime/page-layout";
import { SplitResizeHandle } from "@fpl/core-ui/assistant-ui";
import "@fpl/core-ui/assistant-styles/sidebar.css";
import { AssistantElements } from "@fpl/assistant-runtime/elements";
import {
  AmadeusPageContext,
  createPageBridge,
  useAmadeusBridge,
} from "@features/amadeus/PageContext";

// Exercise the public layout and actual resize control without a model connection.
const { AmadeusPageProvider } = createAssistantPageLayout({
  service: "test",
  ownerOf: (session: string) => session,
  AmadeusPageContext,
  createPageBridge,
  AssistantElements,
  SourceHost: () => null,
  Window: Pane,
  loading: null,
  SplitResizeHandle,
});

function Pane() {
  const bridge = useAmadeusBridge();
  return (
    <>
      <button onClick={() => void bridge.setAmadeusPickMode(true)}>选取</button>
      <textarea aria-label="向 Amadeus 提问" />
    </>
  );
}

function Editor() {
  const bridge = useAmadeusBridge();
  return (
    <>
      <button
        onClick={() =>
          window.dispatchEvent(new Event("future-props:open-amadeus"))
        }
      >
        测试打开事件
      </button>
      <button onClick={() => void bridge.finishAmadeusPick()}>选取结束</button>
    </>
  );
}

createRoot(document.getElementById("root")!).render(
  <AmadeusPageProvider session="owner">
    <Editor />
  </AmadeusPageProvider>,
);
