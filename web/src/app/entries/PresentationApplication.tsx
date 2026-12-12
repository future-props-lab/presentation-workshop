import { useStudioSession } from "@app/StudioAuthGate";
import { PresentationWorkshopRoute } from "@app/routing/PresentationWorkshopRoute";
import type { WorkshopPage } from "@app/routes";
import { WorkshopAssistant } from "@fpl/assistant-runtime/workshop-entry";
import * as assistantLayout from "@features/amadeus/PageProvider";
import { PRESENTATION_WORKSHOP_MODULE as presentation } from "@features/presentation-workshop/module";
import { useAccountPermission } from "@platform/auth/AccountAccess";
import { useWorkshopNavigation, useNavigationGuardRegistration } from "@fpl/navigation";
import { ApplicationUpdate } from "./ApplicationUpdate";
import { ApplicationPage } from "@app/layout/ApplicationPage";

function PresentationWorkspace() {
  const writable = useAccountPermission("content.write");
  const registerNavigationGuard = useNavigationGuardRegistration();
  const { route, navigate } = useWorkshopNavigation(presentation);
  if (!route)
    return (
      <section className="independent-not-found">
        <h1>页面不存在</h1>
        <a href="/apps/presentation-workshop">返回演示文稿工坊</a>
      </section>
    );
  return (
    <PresentationWorkshopRoute
      page={route.page as WorkshopPage}
      projectId={route.projectId}
      readOnly={!writable}
      navigate={navigate}
      registerNavigationGuard={registerNavigationGuard}
    />
  );
}

export default function PresentationApplication() {
  const session = useStudioSession();
  return (
    <WorkshopAssistant
      layout={assistantLayout}
      session={session}
      update={<ApplicationUpdate />}
    >
      <ApplicationPage>
        <PresentationWorkspace />
      </ApplicationPage>
    </WorkshopAssistant>
  );
}
