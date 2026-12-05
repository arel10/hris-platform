import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { RequestsClient } from "./requests-client";

export default async function AttendanceRequestsPage() {
  const me = await requireMe();
  const canReadCorr = can(me, "attendance.correction.read");
  const canReadOt = can(me, "overtime.read");
  if (!canReadCorr && !canReadOt) {
    redirect("/forbidden");
  }

  return (
    <RequestsClient
      canReadCorr={canReadCorr}
      canCreateCorr={can(me, "attendance.correction.create")}
      canApproveCorr={scopeOf(me, "attendance.correction.approve") !== "NONE"}
      canReadOt={canReadOt}
      canCreateOt={can(me, "overtime.create")}
      canApproveOt={scopeOf(me, "overtime.approve") !== "NONE"}
    />
  );
}
