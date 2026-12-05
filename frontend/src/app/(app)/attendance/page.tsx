import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { AttendanceClient } from "./attendance-client";

export default async function AttendancePage() {
  const me = await requireMe();
  const canCheckin = can(me, "attendance.checkin");
  const readScope = scopeOf(me, "attendance.read");
  if (!canCheckin && readScope === "NONE") {
    redirect("/forbidden");
  }

  return (
    <AttendanceClient
      canCheckin={canCheckin}
      readScope={readScope}
      canManage={scopeOf(me, "attendance.manage") === "ALL"}
      canRequestCorrection={can(me, "attendance.correction.create")}
      canRequestOvertime={can(me, "overtime.create")}
    />
  );
}
