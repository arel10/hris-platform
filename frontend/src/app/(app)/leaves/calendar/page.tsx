import { redirect } from "next/navigation";
import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { CalendarClient } from "./calendar-client";

export default async function LeaveCalendarPage() {
  const me = await requireMe();
  if (!can(me, "leave.calendar")) {
    redirect("/forbidden");
  }
  return (
    <CalendarClient
      canFilterDept={scopeOf(me, "leave.calendar") === "ALL"}
      canSyncHolidays={scopeOf(me, "attendance.manage") === "ALL"}
    />
  );
}
